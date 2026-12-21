// The engine of internal/hostedjs: QuickJS (quickjs-ng), shut in as a
// WebAssembly module that internal/appengine runs. It has none of QuickJS's
// own ways out — no files, no processes, no environment (quickjs-libc isn't
// in it) —: the code it runs reaches one host function, hosted, which
// web.js makes fetch, timers and console of.
//
// Two functions, each taking its input as parts, a length of four bytes
// (little-endian) before each:
//
//   compile   name, code, name, code … → the modules' bytecode, in order.
//             Nothing of them runs. An import of a name not given is an
//             error here, not later.
//   run       entry's name, input (JSON), then name, bytecode, name,
//             bytecode …, web.js's among them → the JSON of what the entry
//             module's default(input) gave, once it settled. Bytecode is
//             compile's alone: QuickJS trusts what it reads.
//
// What fails sets the call's error: what was thrown as it words itself,
// then SPLIT and the stack.
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#include "quickjs.h"

#define IMPORT(module, name) __attribute__((import_module(module), import_name(name)))
#define EXPORT(name) __attribute__((export_name(name)))

IMPORT("extism:host/env", "input_length") uint64_t env_input_length(void);
IMPORT("extism:host/env", "input_load_u8") uint32_t env_input_load_u8(uint64_t);
IMPORT("extism:host/env", "input_load_u64") uint64_t env_input_load_u64(uint64_t);
IMPORT("extism:host/env", "alloc") uint64_t env_alloc(uint64_t);
IMPORT("extism:host/env", "free") void env_free(uint64_t);
IMPORT("extism:host/env", "length") uint64_t env_length(uint64_t);
IMPORT("extism:host/env", "load_u8") uint32_t env_load_u8(uint64_t);
IMPORT("extism:host/env", "load_u64") uint64_t env_load_u64(uint64_t);
IMPORT("extism:host/env", "store_u8") void env_store_u8(uint64_t, uint32_t);
IMPORT("extism:host/env", "store_u64") void env_store_u64(uint64_t, uint64_t);
IMPORT("extism:host/env", "output_set") void env_output_set(uint64_t, uint64_t);
IMPORT("extism:host/env", "error_set") void env_error_set(uint64_t);
IMPORT("extism:host/user", "hosted") uint64_t host_hosted(uint64_t);

// The run's memory is bounded by the engine, at 128 MB; QuickJS is told
// less, so that code that takes it all sees an error rather than a trap.
#define MEMORY_LIMIT (104u << 20)
#define STACK_LIMIT (768u << 10)
#define SPLIT '\x1f'

typedef struct {
	uint8_t *data;
	size_t length;
} part;

// store copies bytes out to the host, eight at a time.
static uint64_t store(const uint8_t *data, size_t length) {
	uint64_t offset = env_alloc(length);
	size_t at = 0;
	for (; at + 8 <= length; at += 8) {
		uint64_t word;
		memcpy(&word, data + at, 8);
		env_store_u64(offset + at, word);
	}
	for (; at < length; at++) env_store_u8(offset + at, data[at]);
	return offset;
}

static uint8_t *load(uint64_t offset, size_t length) {
	uint8_t *data = malloc(length + 1);
	if (!data) return NULL;
	size_t at = 0;
	for (; at + 8 <= length; at += 8) {
		uint64_t word = env_load_u64(offset + at);
		memcpy(data + at, &word, 8);
	}
	for (; at < length; at++) data[at] = env_load_u8(offset + at);
	data[length] = 0;
	return data;
}

static int refuse(const char *text) {
	env_error_set(store((const uint8_t *)text, strlen(text)));
	return 1;
}

static uint32_t length_at(const uint8_t *data) {
	return data[0] | data[1] << 8 | data[2] << 16 | (uint32_t)data[3] << 24;
}

// parts reads the call's input: each part with a zero byte after it, as
// QuickJS wants of source. NULL where it doesn't hold together.
static part *parts(size_t *count) {
	size_t length = env_input_length(), at = 0;
	uint8_t *input = malloc(length + 1);
	if (!input) return NULL;
	for (; at + 8 <= length; at += 8) {
		uint64_t word = env_input_load_u64(at);
		memcpy(input + at, &word, 8);
	}
	for (; at < length; at++) input[at] = env_input_load_u8(at);
	size_t found = 0;
	for (at = 0; at + 4 <= length && length_at(input + at) <= length - at - 4; found++) at += 4 + length_at(input + at);
	if (at != length) return NULL;
	part *list = calloc(found + 1, sizeof(part));
	if (!list) return NULL;
	at = 0;
	for (size_t each = 0; each < found; each++) {
		size_t size = length_at(input + at);
		list[each].length = size;
		list[each].data = malloc(size + 1);
		if (!list[each].data) return NULL;
		memcpy(list[each].data, input + at + 4, size);
		list[each].data[size] = 0;
		at += 4 + size;
	}
	free(input);
	*count = found;
	return list;
}

// failed sets the call's error from what was thrown.
static int failed_with(JSContext *ctx, JSValue thrown) {
	const char *text = JS_ToCString(ctx, thrown);
	const char *stack = NULL;
	if (JS_IsObject(thrown)) {
		JSValue held = JS_GetPropertyStr(ctx, thrown, "stack");
		if (JS_IsString(held)) stack = JS_ToCString(ctx, held);
		JS_FreeValue(ctx, held);
	}
	if (!text) return refuse("The code threw something that has no words.");
	size_t first = strlen(text), second = stack ? strlen(stack) : 0;
	char *said = malloc(first + second + 2);
	if (!said) return refuse(text);
	memcpy(said, text, first);
	said[first] = SPLIT;
	if (second) memcpy(said + first + 1, stack, second);
	said[first + 1 + second] = 0;
	return refuse(said);
}

static int failed(JSContext *ctx) { return failed_with(ctx, JS_GetException(ctx)); }

// ask(head, body) is the host function as web.js calls it: a string and
// bytes or nothing, answered by [string, ArrayBuffer].
static JSValue js_ask(JSContext *ctx, JSValueConst self, int argc, JSValueConst *argv) {
	size_t head_length, body_length = 0;
	const char *head = JS_ToCStringLen(ctx, &head_length, argv[0]);
	if (!head) return JS_EXCEPTION;
	const uint8_t *body = NULL;
	if (argc > 1 && !JS_IsUndefined(argv[1])) {
		body = JS_GetArrayBuffer(ctx, &body_length, argv[1]);
		if (!body && body_length) {
			JS_FreeCString(ctx, head);
			return JS_EXCEPTION;
		}
	}
	size_t length = 4 + head_length + body_length;
	uint8_t *asked = js_malloc(ctx, length);
	if (!asked) {
		JS_FreeCString(ctx, head);
		return JS_EXCEPTION;
	}
	asked[0] = head_length, asked[1] = head_length >> 8, asked[2] = head_length >> 16, asked[3] = head_length >> 24;
	memcpy(asked + 4, head, head_length);
	if (body_length) memcpy(asked + 4 + head_length, body, body_length);
	JS_FreeCString(ctx, head);
	uint64_t sent = store(asked, length);
	js_free(ctx, asked);
	uint64_t came = host_hosted(sent);
	env_free(sent);
	length = env_length(came);
	uint8_t *answer = load(came, length);
	env_free(came);
	if (!answer) return JS_ThrowOutOfMemory(ctx);
	if (length < 4 || length_at(answer) > length - 4) {
		free(answer);
		return JS_ThrowInternalError(ctx, "the host's answer doesn't read");
	}
	head_length = length_at(answer);
	JSValue pair = JS_NewArray(ctx);
	JS_SetPropertyUint32(ctx, pair, 0, JS_NewStringLen(ctx, (char *)answer + 4, head_length));
	JS_SetPropertyUint32(ctx, pair, 1, JS_NewArrayBufferCopy(ctx, answer + 4 + head_length, length - 4 - head_length));
	free(answer);
	return pair;
}

// random(buffer) fills an ArrayBuffer with random bytes, WASI's: the host's own.
static JSValue js_random(JSContext *ctx, JSValueConst self, int argc, JSValueConst *argv) {
	size_t length = 0;
	uint8_t *bytes = JS_GetArrayBuffer(ctx, &length, argv[0]);
	if (bytes && length) arc4random_buf(bytes, length);
	return JS_UNDEFINED;
}

// utf8(text) is a text's bytes as an ArrayBuffer, and text(buffer) the text
// bytes are, each wrong sequence of them read as U+FFFD.
static JSValue js_utf8(JSContext *ctx, JSValueConst self, int argc, JSValueConst *argv) {
	size_t length;
	const char *bytes = JS_ToCStringLen(ctx, &length, argv[0]);
	if (!bytes) return JS_EXCEPTION;
	JSValue buffer = JS_NewArrayBufferCopy(ctx, (const uint8_t *)bytes, length);
	JS_FreeCString(ctx, bytes);
	return buffer;
}

// whole is the length of the character that begins at bytes, and where they
// aren't one, 0, with in *wrong how many of them one U+FFFD stands for.
static size_t whole(const uint8_t *bytes, size_t length, size_t *wrong) {
	uint8_t first = bytes[0], low = 0x80, high = 0xbf;
	size_t size = first < 0x80 ? 1 : first >= 0xc2 && first <= 0xdf ? 2 : (first & 0xf0) == 0xe0 ? 3 : first >= 0xf0 && first <= 0xf4 ? 4 : 0;
	if (first == 0xe0) low = 0xa0;
	if (first == 0xed) high = 0x9f;
	if (first == 0xf0) low = 0x90;
	if (first == 0xf4) high = 0x8f;
	*wrong = 1;
	for (size_t at = 1; at < size; at++, low = 0x80, high = 0xbf) {
		if (at >= length || bytes[at] < low || bytes[at] > high) return 0;
		*wrong = at + 1;
	}
	return size;
}

static JSValue js_text(JSContext *ctx, JSValueConst self, int argc, JSValueConst *argv) {
	size_t length = 0, size = 0, wrong;
	const uint8_t *bytes = JS_GetArrayBuffer(ctx, &length, argv[0]);
	if (!length) return JS_NewStringLen(ctx, "", 0);
	// At most three bytes for each wrong one.
	uint8_t *right = js_malloc(ctx, length * 3);
	if (!right) return JS_EXCEPTION;
	for (size_t at = 0; at < length;) {
		size_t taken = whole(bytes + at, length - at, &wrong);
		memcpy(right + size, taken ? bytes + at : (const uint8_t *)"\xef\xbf\xbd", taken ? taken : 3);
		size += taken ? taken : 3;
		at += taken ? taken : wrong;
	}
	JSValue text = JS_NewStringLen(ctx, (const char *)right, size);
	js_free(ctx, right);
	return text;
}

// The modules given, name and code or bytecode in turn, for an import to be
// found by its name.
static struct {
	part *list;
	size_t count;
	bool compiled;
} given;

static JSModuleDef *load_given(JSContext *ctx, const char *name, void *opaque) {
	for (size_t each = 0; each + 1 < given.count; each += 2) {
		if (strcmp((char *)given.list[each].data, name)) continue;
		part code = given.list[each + 1];
		JSValue module = given.compiled ? JS_ReadObject(ctx, code.data, code.length, JS_READ_OBJ_BYTECODE)
			: JS_Eval(ctx, (char *)code.data, code.length, name, JS_EVAL_TYPE_MODULE | JS_EVAL_FLAG_COMPILE_ONLY);
		if (JS_IsException(module) || JS_VALUE_GET_TAG(module) != JS_TAG_MODULE) return NULL;
		JSModuleDef *found = JS_VALUE_GET_PTR(module);
		// import.meta.url: the module by its name, as a file there would be.
		char *address = js_malloc(ctx, strlen(name) + sizeof "file:///");
		if (!address) return NULL;
		strcat(strcpy(address, "file:///"), name);
		JS_SetPropertyStr(ctx, JS_GetImportMeta(ctx, found), "url", JS_NewString(ctx, address));
		js_free(ctx, address);
		return found;
	}
	JS_ThrowReferenceError(ctx, "the code imports '%s', which isn't among its modules", name);
	return NULL;
}

// engine makes the runtime a call runs in, bounded.
static JSContext *engine(void) {
	JSRuntime *rt = JS_NewRuntime();
	JS_SetMemoryLimit(rt, MEMORY_LIMIT);
	JS_SetMaxStackSize(rt, STACK_LIMIT);
	JS_SetModuleLoaderFunc(rt, NULL, load_given, NULL);
	return JS_NewContext(rt);
}

EXPORT("compile") int compile(void) {
	given.list = parts(&given.count);
	if (!given.list || given.count % 2) return refuse("the modules don't read");
	JSContext *ctx = engine();
	uint8_t *output = NULL;
	size_t length = 0;
	for (size_t each = 0; each < given.count; each += 2) {
		JSValue module = JS_Eval(ctx, (char *)given.list[each + 1].data, given.list[each + 1].length, (char *)given.list[each].data,
			JS_EVAL_TYPE_MODULE | JS_EVAL_FLAG_COMPILE_ONLY);
		if (JS_IsException(module)) return failed(ctx);
		size_t size = 0;
		uint8_t *bytes = JS_WriteObject(ctx, &size, module, JS_WRITE_OBJ_BYTECODE | JS_WRITE_OBJ_STRIP_SOURCE);
		if (!bytes) return failed(ctx);
		uint8_t *grown = realloc(output, length + 4 + size);
		if (!grown) return refuse("the modules are too large");
		output = grown;
		output[length] = size, output[length + 1] = size >> 8, output[length + 2] = size >> 16, output[length + 3] = size >> 24;
		memcpy(output + length + 4, bytes, size);
		length += 4 + size;
		js_free(ctx, bytes);
	}
	env_output_set(store(output, length), length);
	return 0;
}

// WEB is the module that gives the code fetch, timers and the other names
// of the web (web.js).
#define WEB "hosted:web"

static JSValue turn = JS_UNDEFINED, lost = JS_UNDEFINED;

// rejected tells web.js of a promise that failed with no one to hear it, and
// when someone does after all.
static void rejected(JSContext *ctx, JSValueConst promise, JSValueConst reason, bool handled, void *opaque) {
	if (JS_IsUndefined(lost)) return;
	JSValueConst said[3] = { promise, reason, handled ? JS_TRUE : JS_FALSE };
	JS_FreeValue(ctx, JS_Call(ctx, lost, JS_UNDEFINED, 3, said));
}

// settled runs what is due until a promise settles, and answers what it
// settled with: with no job left, web.js's turn waits for a timer or an
// answer, or says there is nothing to wait for.
static JSValue settled(JSContext *ctx, JSValue value) {
	JSRuntime *rt = JS_GetRuntime(ctx);
	for (;;) {
		JSContext *ran;
		int done;
		while ((done = JS_ExecutePendingJob(rt, &ran)) > 0) {}
		// A job that failed with nothing left to hear it — memory run out
		// as an awaited promise was settled — fails the run, saying why,
		// rather than leave the promise waiting for nothing.
		if (done < 0) return JS_Throw(ctx, JS_GetException(ran));
		JSPromiseStateEnum state = JS_PromiseState(ctx, value);
		if (state == JS_PROMISE_FULFILLED) return JS_PromiseResult(ctx, value);
		if (state == JS_PROMISE_REJECTED) return JS_Throw(ctx, JS_PromiseResult(ctx, value));
		if (state != JS_PROMISE_PENDING) return value;
		JSValue went = JS_IsUndefined(turn) ? JS_FALSE : JS_Call(ctx, turn, JS_UNDEFINED, 0, NULL);
		if (JS_IsException(went)) return went;
		if (!JS_ToBool(ctx, went)) return JS_ThrowInternalError(ctx, "the code never ended: it waits for something that never comes");
	}
}

// evaluated finds a module and runs it; NULL where that failed.
static JSModuleDef *evaluated(JSContext *ctx, const char *name) {
	JSModuleDef *module = load_given(ctx, name, NULL);
	if (!module || JS_ResolveModule(ctx, JS_MKPTR(JS_TAG_MODULE, module)) < 0) return NULL;
	JSValue done = JS_EvalFunction(ctx, JS_MKPTR(JS_TAG_MODULE, module));
	return JS_IsException(done) || JS_IsException(settled(ctx, done)) ? NULL : module;
}

EXPORT("run") int run(void) {
	size_t count = 0;
	part *list = parts(&count);
	if (!list || count < 4 || count % 2) return refuse("the run doesn't read");
	const char *name = (char *)list[0].data;
	given.list = list + 2, given.count = count - 2, given.compiled = true;
	JSContext *ctx = engine();
	JS_SetHostPromiseRejectionTracker(JS_GetRuntime(ctx), rejected, NULL);
	// web.js takes these from the global object, where no code finds them
	// after it, and leaves turn, lost and ended on the same one.
	JSValue hosted = JS_NewObject(ctx);
	JS_SetPropertyStr(ctx, hosted, "ask", JS_NewCFunction(ctx, js_ask, "ask", 2));
	JS_SetPropertyStr(ctx, hosted, "random", JS_NewCFunction(ctx, js_random, "random", 1));
	JS_SetPropertyStr(ctx, hosted, "utf8", JS_NewCFunction(ctx, js_utf8, "utf8", 1));
	JS_SetPropertyStr(ctx, hosted, "text", JS_NewCFunction(ctx, js_text, "text", 1));
	JS_SetPropertyStr(ctx, JS_GetGlobalObject(ctx), "hosted", JS_DupValue(ctx, hosted));
	if (!evaluated(ctx, WEB)) return failed(ctx);
	turn = JS_GetPropertyStr(ctx, hosted, "turn");
	lost = JS_GetPropertyStr(ctx, hosted, "lost");
	JSModuleDef *entry = evaluated(ctx, name);
	if (!entry) return failed(ctx);
	JSValue begin = JS_GetPropertyStr(ctx, JS_GetModuleNamespace(ctx, entry), "default");
	if (!JS_IsFunction(ctx, begin)) return refuse("the entry module has no default function");
	JSValue input = JS_ParseJSON(ctx, (char *)list[1].data, list[1].length, "input");
	if (JS_IsException(input)) return failed(ctx);
	JSValue value = JS_Call(ctx, begin, JS_UNDEFINED, 1, &input);
	if (JS_IsException(value)) return failed(ctx);
	if (JS_IsException(value = settled(ctx, value))) return failed(ctx);
	if (JS_IsException(JS_Call(ctx, JS_GetPropertyStr(ctx, hosted, "ended"), JS_UNDEFINED, 0, NULL))) return failed(ctx);
	JSValue text = JS_JSONStringify(ctx, value, JS_UNDEFINED, JS_UNDEFINED);
	if (JS_IsException(text)) return failed(ctx);
	size_t length = 0;
	const char *said = JS_IsUndefined(text) ? NULL : JS_ToCStringLen(ctx, &length, text);
	if (said) env_output_set(store((const uint8_t *)said, length), length);
	else env_output_set(store((const uint8_t *)"null", 4), 4);
	// The instance ends with the call: nothing is freed for the next.
	return 0;
}
