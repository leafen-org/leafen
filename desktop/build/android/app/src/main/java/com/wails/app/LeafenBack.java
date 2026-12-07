package com.wails.app;

import android.webkit.WebView;

/**
 * Android's back in the app, after full screen has had it
 * (LeafenFullScreen): the page is asked first and closes what is open over
 * it — a window, menu or sheet as at Escape, else the phone's drawer — as
 * Notion's Android app does (web/src/components/shell/deviceBack.ts); with
 * nothing open, back goes to the page before, and at the first page Android
 * takes it as its own back does, leaving the app. A page that does not
 * answer (one from elsewhere, or still loading) is gone back from the same way.
 */
final class LeafenBack {
    private static final String ASK = "typeof leafenDeviceBack==='function'&&leafenDeviceBack()===true";

    private LeafenBack() {}

    static void press(WebView view, Runnable leave) {
        view.evaluateJavascript(ASK, taken -> {
            if ("true".equals(taken)) return;
            if (view.canGoBack()) view.goBack();
            else leave.run();
        });
    }
}
