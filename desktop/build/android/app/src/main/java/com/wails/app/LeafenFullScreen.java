package com.wails.app;

import android.graphics.Color;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.webkit.WebChromeClient;
import android.widget.FrameLayout;

import androidx.activity.ComponentActivity;
import androidx.activity.OnBackPressedCallback;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsCompat;
import androidx.core.view.WindowInsetsControllerCompat;

/**
 * The page's full screen: a video's full screen button and the page's own
 * requestFullscreen (a slideshow). The WebView hands over the view to show;
 * it covers the whole window with Android's status and navigation bars
 * hidden (a swipe from the edge shows them for a moment), and turns with the
 * phone as the window does. Android's back leaves full screen before it
 * goes back in the page; the page leaving full screen itself (its own exit
 * button or document.exitFullscreen) takes the view away the same way.
 */
final class LeafenFullScreen {
    private final ComponentActivity activity;
    private final OnBackPressedCallback back = new OnBackPressedCallback(false) {
        @Override
        public void handleOnBackPressed() {
            leave();
        }
    };

    private View shown;
    private WebChromeClient.CustomViewCallback callback;

    LeafenFullScreen(ComponentActivity activity) {
        this.activity = activity;
        activity.getOnBackPressedDispatcher().addCallback(activity, back);
    }

    void show(View view, WebChromeClient.CustomViewCallback callback) {
        if (shown != null) {
            // One full screen at a time; the page's second ask is turned down.
            callback.onCustomViewHidden();
            return;
        }
        shown = view;
        this.callback = callback;
        view.setBackgroundColor(Color.BLACK);
        decor().addView(view, new FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT));
        WindowInsetsControllerCompat bars = bars();
        bars.setSystemBarsBehavior(WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
        bars.hide(WindowInsetsCompat.Type.systemBars());
        back.setEnabled(true);
    }

    /** The page left full screen; its view goes and the bars come back. */
    void hide() {
        back.setEnabled(false);
        callback = null;
        if (shown == null) return;
        decor().removeView(shown);
        shown = null;
        bars().show(WindowInsetsCompat.Type.systemBars());
    }

    // Back pressed: the page is told it left full screen, then the view goes.
    private void leave() {
        WebChromeClient.CustomViewCallback told = callback;
        callback = null;
        if (told != null) told.onCustomViewHidden();
        hide();
    }

    private FrameLayout decor() {
        return (FrameLayout) activity.getWindow().getDecorView();
    }

    private WindowInsetsControllerCompat bars() {
        Window window = activity.getWindow();
        return WindowCompat.getInsetsController(window, window.getDecorView());
    }
}
