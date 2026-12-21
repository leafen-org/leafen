// The runner around a function an app deployed to run on the server, as
// Slack's own runs a function file its CLI bundled: handed one event, it
// names what the file expects to find (Deno.env, Deno.version, Deno.build),
// imports the file, and calls its handler for the event. For
// function_executed that is the function itself, whose answer it completes
// the step with (functions.completeSuccess, functions.completeError) unless
// the function says it completes it later; for what a person did with what
// the function drew (block_actions, view_submission, view_closed,
// block_suggestion) it is the handler the function added, whose answer is
// the app's.
//
// What the file asks of Deno beyond those names throws, naming it: the
// code has no files, processes or environment here.

const slackAPI = "https://slack.com/api/";

function provide(variables) {
  const env = { ...variables };
  const deno = {
    version: Object.freeze({ deno: "2.9.9", v8: "", typescript: "" }),
    build: Object.freeze({ os: "linux", arch: "x86_64", target: "x86_64-unknown-linux-gnu", vendor: "unknown" }),
    env: Object.freeze({
      get: (name) => env[name],
      has: (name) => Object.hasOwn(env, name),
      toObject: () => ({ ...env }),
      set: (name, value) => { env[name] = String(value); },
      delete: (name) => { delete env[name]; },
    }),
    cwd: () => "/",
  };
  globalThis.Deno = new Proxy(deno, {
    get(target, name) {
      if (typeof name === "symbol" || name in target) return target[name];
      throw new Error(`Deno.${String(name)} isn't available to a function run on this server`);
    },
  });
}

// call calls a Web API method with the step's token, as the SDK's client
// does: where the app's variables say (SLACK_API_URL), else Slack's address,
// which this server answers itself.
async function call(env, token, method, args) {
  const form = new URLSearchParams(Object.entries(args).map(([name, value]) => [name, typeof value === "string" ? value : JSON.stringify(value)]));
  const answer = await fetch((env.SLACK_API_URL ?? slackAPI) + method, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/x-www-form-urlencoded" },
    body: form.toString(),
  });
  const said = await answer.json();
  if (!said.ok) throw new Error(`${method} failed: ${said.error}`);
  return said;
}

const handlers = { block_actions: "blockActions", view_submission: "viewSubmission", view_closed: "viewClosed", block_suggestion: "blockSuggestion" };

async function dispatch(module, { body, context }) {
  const type = body?.event?.type ?? body?.type;
  const env = context.variables ?? {};
  const token = body.bot_access_token ?? body.event?.bot_access_token ?? context.bot_access_token;
  const given = {
    body, env, token, team_id: context.team_id, enterprise_id: body.enterprise_id ?? "",
    inputs: body.event?.inputs ?? body.function_data?.inputs ?? {},
  };
  if (type === "function_executed") {
    const { completed = true, outputs = {}, error } = (await module.default({ ...given, event: body.event })) ?? {};
    const execution = body.event.function_execution_id;
    if (error) await call(env, token, "functions.completeError", { error, function_execution_id: execution });
    else if (completed) await call(env, token, "functions.completeSuccess", { outputs, function_execution_id: execution });
    return {};
  }
  const name = handlers[type];
  const handler = name && (module[name] ?? module.default?.[name]);
  if (!handler) throw new Error(`The function handles no ${type}`);
  const what = type === "block_actions" ? { action: body.actions?.[0] } : { view: body.view };
  return (await handler({ ...given, ...what })) ?? {};
}

export default async (input) => {
  provide(input.context.variables ?? {});
  return dispatch(await import("function.js"), input);
};
