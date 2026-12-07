package com.wails.app;

import android.Manifest;
import android.app.Activity;
import android.content.ClipData;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.provider.MediaStore;
import android.util.Log;
import android.webkit.MimeTypeMap;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;

import androidx.activity.ComponentActivity;
import androidx.activity.result.ActivityResult;
import androidx.activity.result.ActivityResultLauncher;
import androidx.activity.result.PickVisualMediaRequest;
import androidx.activity.result.contract.ActivityResultContracts;
import androidx.core.content.ContextCompat;
import androidx.core.content.FileProvider;

import java.io.File;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;

/**
 * The page's file fields (an input of type file): Android's own picker,
 * opened the way the field asks. A field that asks for the camera (capture)
 * opens the camera straight away, for a photo or, when it asks for videos
 * only, a video; Android asks for the camera first if it has not been
 * allowed. A field that asks only for pictures, videos or both opens
 * Android's photo picker; any other field opens Android's file picker,
 * showing only the kinds the field names (by type or by extension), or
 * every file when one of them has no known type. A field that takes several
 * files lets several be picked. Whatever was picked goes to the field; a
 * cancel, a refused camera or an empty capture gives the field nothing, as a
 * browser's cancel does.
 */
final class LeafenFileChooser {
    private static final String TAG = "LeafenFileChooser";
    // The WebView's mode for a folder field (webkitdirectory); not in the public API.
    private static final int MODE_OPEN_FOLDER = 2;

    private final ComponentActivity activity;
    private final ActivityResultLauncher<Intent> files;
    private final ActivityResultLauncher<PickVisualMediaRequest> media;
    private final ActivityResultLauncher<PickVisualMediaRequest> severalMedia;
    private final ActivityResultLauncher<Intent> shoot;
    private final ActivityResultLauncher<String> camera;

    // The field waiting for its files, and where the camera writes while it is open.
    private ValueCallback<Uri[]> waiting;
    private Uri captured;
    private File capturedFile;
    private boolean capturedVideo;

    /** Registers the pickers; call while the activity is created, as Android requires. */
    LeafenFileChooser(ComponentActivity activity) {
        this.activity = activity;
        files = activity.registerForActivityResult(
                new ActivityResultContracts.StartActivityForResult(), this::picked);
        media = activity.registerForActivityResult(
                new ActivityResultContracts.PickVisualMedia(), uri -> give(uri == null ? null : new Uri[]{uri}));
        severalMedia = activity.registerForActivityResult(
                new ActivityResultContracts.PickMultipleVisualMedia(),
                uris -> give(uris == null || uris.isEmpty() ? null : uris.toArray(new Uri[0])));
        shoot = activity.registerForActivityResult(new ActivityResultContracts.StartActivityForResult(), this::taken);
        camera = activity.registerForActivityResult(new ActivityResultContracts.RequestPermission(), allowed -> {
            if (allowed) capture(capturedVideo);
            else give(null);
        });
    }

    /** Opens the picker the field asks for; the WebView gets its answer through the callback. */
    boolean show(ValueCallback<Uri[]> callback, WebChromeClient.FileChooserParams params) {
        // A field still waiting (its picker never answered) gets nothing, so the WebView can open the next one.
        give(null);
        waiting = callback;
        Set<String> types = kinds(params.getAcceptTypes());
        boolean several = params.getMode() == WebChromeClient.FileChooserParams.MODE_OPEN_MULTIPLE
                || params.getMode() == MODE_OPEN_FOLDER;
        try {
            if (params.isCaptureEnabled() && broadMedia(types)) {
                capturedVideo = types.size() == 1 && types.contains("video/*");
                if (ContextCompat.checkSelfPermission(activity, Manifest.permission.CAMERA)
                        == PackageManager.PERMISSION_GRANTED) {
                    capture(capturedVideo);
                } else {
                    camera.launch(Manifest.permission.CAMERA);
                }
            } else if (broadMedia(types)) {
                ActivityResultContracts.PickVisualMedia.VisualMediaType kind = types.size() > 1
                        ? ActivityResultContracts.PickVisualMedia.ImageAndVideo.INSTANCE
                        : types.contains("video/*") ? ActivityResultContracts.PickVisualMedia.VideoOnly.INSTANCE
                        : ActivityResultContracts.PickVisualMedia.ImageOnly.INSTANCE;
                PickVisualMediaRequest request = new PickVisualMediaRequest.Builder().setMediaType(kind).build();
                if (several) severalMedia.launch(request);
                else media.launch(request);
            } else {
                files.launch(pickIntent(types, several));
            }
        } catch (RuntimeException error) {
            Log.w(TAG, "No picker opened", error);
            give(null);
        }
        return true;
    }

    // Whether the field asks for pictures, videos or both and nothing narrower.
    private static boolean broadMedia(Set<String> types) {
        if (types.isEmpty()) return false;
        for (String type : types) {
            if (!type.equals("image/*") && !type.equals("video/*")) return false;
        }
        return true;
    }

    // The field's kinds as types; empty when any file goes (no accept, or a kind with no known type).
    private static Set<String> kinds(String[] accept) {
        Set<String> types = new LinkedHashSet<>();
        if (accept == null) return types;
        for (String each : accept) {
            for (String part : each.split(",")) {
                String kind = part.trim().toLowerCase(Locale.ROOT);
                if (kind.isEmpty()) continue;
                if (kind.startsWith(".")) {
                    kind = MimeTypeMap.getSingleton().getMimeTypeFromExtension(kind.substring(kind.lastIndexOf('.') + 1));
                }
                if (kind == null || !kind.contains("/") || kind.equals("*/*")) return new LinkedHashSet<>();
                types.add(kind);
            }
        }
        return types;
    }

    private static Intent pickIntent(Set<String> types, boolean several) {
        Intent intent = new Intent(Intent.ACTION_GET_CONTENT);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        intent.setType(types.size() == 1 ? types.iterator().next() : "*/*");
        if (types.size() > 1) intent.putExtra(Intent.EXTRA_MIME_TYPES, types.toArray(new String[0]));
        if (several) intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
        return intent;
    }

    private void capture(boolean asVideo) {
        try {
            File folder = new File(activity.getCacheDir(), "captures");
            if (!folder.exists() && !folder.mkdirs()) throw new IllegalStateException("no captures folder");
            capturedFile = new File(folder, "capture_" + System.currentTimeMillis() + (asVideo ? ".mp4" : ".jpg"));
            captured = FileProvider.getUriForFile(activity, activity.getPackageName() + ".fileprovider", capturedFile);
            Intent intent = new Intent(asVideo ? MediaStore.ACTION_VIDEO_CAPTURE : MediaStore.ACTION_IMAGE_CAPTURE);
            intent.putExtra(MediaStore.EXTRA_OUTPUT, captured);
            intent.addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION | Intent.FLAG_GRANT_READ_URI_PERMISSION);
            shoot.launch(intent);
        } catch (RuntimeException error) {
            Log.w(TAG, "No camera opened", error);
            captured = null;
            capturedFile = null;
            give(null);
        }
    }

    private void taken(ActivityResult result) {
        Uri uri = captured;
        File file = capturedFile;
        captured = null;
        capturedFile = null;
        if (file != null && file.length() > 0) {
            give(new Uri[]{uri});
            return;
        }
        // A cancelled camera may leave the empty file it was given.
        if (file != null && file.exists() && !file.delete()) Log.w(TAG, "Empty capture kept");
        // Some camera apps (often for video) keep the capture themselves and hand back its address.
        Intent data = result.getData();
        boolean handed = result.getResultCode() == Activity.RESULT_OK && data != null && data.getData() != null;
        give(handed ? new Uri[]{data.getData()} : null);
    }

    private void picked(ActivityResult result) {
        Intent data = result.getData();
        if (result.getResultCode() != Activity.RESULT_OK || data == null) {
            give(null);
            return;
        }
        List<Uri> uris = new ArrayList<>();
        ClipData clip = data.getClipData();
        if (clip != null) {
            for (int i = 0; i < clip.getItemCount(); i++) {
                if (clip.getItemAt(i).getUri() != null) uris.add(clip.getItemAt(i).getUri());
            }
        } else if (data.getData() != null) {
            uris.add(data.getData());
        }
        give(uris.isEmpty() ? null : uris.toArray(new Uri[0]));
    }

    private void give(Uri[] uris) {
        ValueCallback<Uri[]> callback = waiting;
        waiting = null;
        if (callback != null) callback.onReceiveValue(uris);
    }
}
