package com.wails.app;

import android.Manifest;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.view.View;
import android.webkit.GeolocationPermissions;
import android.webkit.JsPromptResult;
import android.webkit.JsResult;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebView;

import androidx.activity.ComponentActivity;
import androidx.activity.result.ActivityResultLauncher;
import androidx.activity.result.contract.ActivityResultContracts;
import androidx.core.content.ContextCompat;

import java.util.ArrayList;
import java.util.List;

/**
 * The window's chrome client. A place's "Current location"
 * (navigator.geolocation in the app's page): with no chrome client the
 * WebView refuses every location ask without asking anyone, and an app that
 * has not asked Android for location gets no position either. Here the app's
 * own page, never another origin, is answered by Android's location
 * permission: allowed already, the page is let through; not yet, Android
 * asks the person once (precise or approximate), and their answer lets the
 * page through or refuses it, so the page says where location is turned on
 * for Leafen. The WebView keeps no answer of its own (retain is false), so
 * a permission turned off later in Android's settings refuses the next ask.
 *
 * The page's file fields open Android's own picker (LeafenFileChooser), and
 * its full screen covers the window (LeafenFullScreen).
 *
 * Everything else stays as the WebView does it with no chrome client: the
 * page's alert, confirm, prompt and leave-page dialogs are refused without
 * a window, camera and microphone asks are refused.
 */
public final class LeafenChromeClient extends WebChromeClient {
    private static final String PAGE_SCHEME = "https";
    private static final String PAGE_HOST = "wails.localhost";

    private final ComponentActivity activity;
    private final WebView webView;
    private final ActivityResultLauncher<String[]> ask;
    private final LeafenFileChooser files;
    private final LeafenFullScreen fullScreen;
    // The page's asks waiting on Android's answer; one system ask serves them all.
    private final List<Waiting> waiting = new ArrayList<>();
    private boolean asking;

    private static final class Waiting {
        final String origin;
        final GeolocationPermissions.Callback callback;

        Waiting(String origin, GeolocationPermissions.Callback callback) {
            this.origin = origin;
            this.callback = callback;
        }
    }

    private LeafenChromeClient(WebView webView, ComponentActivity activity) {
        this.activity = activity;
        this.webView = webView;
        // Registered while the activity is created, as Android requires.
        this.ask = activity.registerForActivityResult(
                new ActivityResultContracts.RequestMultiplePermissions(), granted -> answer());
        this.files = new LeafenFileChooser(activity);
        this.fullScreen = new LeafenFullScreen(activity);
    }

    /** Sets the window's chrome client; call from the activity's onCreate. */
    public static void attach(WebView webView, ComponentActivity activity) {
        webView.setWebChromeClient(new LeafenChromeClient(webView, activity));
    }

    private boolean allowed() {
        return ContextCompat.checkSelfPermission(activity, Manifest.permission.ACCESS_FINE_LOCATION)
                == PackageManager.PERMISSION_GRANTED
                || ContextCompat.checkSelfPermission(activity, Manifest.permission.ACCESS_COARSE_LOCATION)
                == PackageManager.PERMISSION_GRANTED;
    }

    private static boolean ownPage(String origin) {
        if (origin == null) return false;
        Uri uri = Uri.parse(origin);
        return PAGE_SCHEME.equals(uri.getScheme()) && PAGE_HOST.equals(uri.getHost()) && uri.getPort() == -1;
    }

    @Override
    public void onGeolocationPermissionsShowPrompt(String origin, GeolocationPermissions.Callback callback) {
        if (!ownPage(origin)) {
            callback.invoke(origin, false, false);
            return;
        }
        if (allowed()) {
            callback.invoke(origin, true, false);
            return;
        }
        waiting.add(new Waiting(origin, callback));
        if (asking) return;
        asking = true;
        // Android's ask covers the page, so the page loses focus until the answer, as a page in a
        // browser does under a permission window: a location request's wait counts only while
        // the page is in front (placeCurrentPosition.ts), and a WebView keeps its focus otherwise.
        webView.clearFocus();
        try {
            ask.launch(new String[]{
                    Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION});
        } catch (RuntimeException error) {
            answer();
        }
    }

    @Override
    public void onGeolocationPermissionsHidePrompt() {
        // The page gave up its ask (it went away); Android's answer, when it comes, has no one to tell.
        waiting.clear();
    }

    private void answer() {
        asking = false;
        webView.requestFocus();
        boolean allow = allowed();
        List<Waiting> told = new ArrayList<>(waiting);
        waiting.clear();
        for (Waiting each : told) each.callback.invoke(each.origin, allow, false);
    }

    @Override
    public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback, FileChooserParams params) {
        return files.show(callback, params);
    }

    @Override
    public void onShowCustomView(View view, CustomViewCallback callback) {
        fullScreen.show(view, callback);
    }

    @Override
    public void onHideCustomView() {
        fullScreen.hide();
    }

    @Override
    public boolean onJsAlert(WebView view, String url, String message, JsResult result) {
        result.cancel();
        return true;
    }

    @Override
    public boolean onJsConfirm(WebView view, String url, String message, JsResult result) {
        result.cancel();
        return true;
    }

    @Override
    public boolean onJsPrompt(WebView view, String url, String message, String defaultValue, JsPromptResult result) {
        result.cancel();
        return true;
    }

    @Override
    public boolean onJsBeforeUnload(WebView view, String url, String message, JsResult result) {
        result.cancel();
        return true;
    }
}
