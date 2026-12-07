package com.wails.app;

import android.app.Activity;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ColorFilter;
import android.graphics.Paint;
import android.graphics.PixelFormat;
import android.graphics.Rect;
import android.graphics.drawable.Drawable;
import android.util.Log;
import android.view.View;
import android.view.Window;
import android.webkit.WebView;

import androidx.core.content.ContextCompat;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsCompat;
import androidx.core.view.WindowInsetsControllerCompat;

import org.json.JSONObject;

/**
 * Android's status bar and navigation bar around the page. Until the page
 * draws they are the launch screen's ground (themes.xml), white, or Notion's
 * dark launch ground in dark mode, as Notion's Android app starts; then the
 * status bar takes the color at the top of the screen and the navigation bar
 * the screen's own at its bottom, which the page tells as its screens and
 * theme change (appearance_android.go, lib/screenEdgeColours.ts), as Notion's
 * Android app's bars follow each screen. Their icons stay readable on them.
 *
 * Android 15 and later lay the app out from edge to edge: the bars are
 * see-through and keep no color of their own, and the page's container
 * keeps clear of them by its padding (activity_main.xml). The same colors
 * are painted there, under the bars, so they look the same on every
 * Android; before 15 the bars' own colors cover that ground.
 */
final class LeafenSystemBars {
    private static final String TAG = "LeafenSystemBars";

    private LeafenSystemBars() {}

    /**
     * The web view's own ground, where nothing of a page is drawn yet: the
     * launch screen's (colors.xml), so a start goes from the launch screen
     * to the first screen at once, as Notion's Android app's. Left alone, a
     * web view in dark mode shows black for about half a second between the
     * launch screen and the page's first frame (seen on a Galaxy A90). Set
     * again as the look changes, for a page loaded again later.
     */
    static void groundWebView(Activity activity, WebView webView) {
        webView.setBackgroundColor(ContextCompat.getColor(activity, R.color.leafen_launch));
    }

    /**
     * json: {"style":"light|dark|default","status":"#rrggbb",
     * "navigation":"#rrggbb","hidden":bool}. "light" is light (white) icons,
     * for a dark ground; "dark" dark icons. Each color, when given, is its
     * bar's ground. The status bar is hidden or shown only when "hidden" is
     * given, so a page's full screen keeps its bars hidden through a theme
     * change.
     */
    static void apply(Activity activity, String json) {
        try {
            JSONObject options = new JSONObject(json);
            Window window = activity.getWindow();
            Ground ground = Ground.under(activity.findViewById(R.id.main_container));
            String status = options.optString("status", "");
            if (!status.isEmpty()) {
                int color = Color.parseColor(status);
                window.setStatusBarColor(color);
                if (ground != null) ground.status = color;
            }
            String navigation = options.optString("navigation", "");
            if (!navigation.isEmpty()) {
                int color = Color.parseColor(navigation);
                window.setNavigationBarColor(color);
                if (ground != null) ground.navigation = color;
            }
            if (ground != null) ground.invalidateSelf();
            WindowInsetsControllerCompat bars = WindowCompat.getInsetsController(window, window.getDecorView());
            String style = options.optString("style", "default");
            if ("dark".equals(style) || "light".equals(style)) {
                boolean darkIcons = "dark".equals(style);
                bars.setAppearanceLightStatusBars(darkIcons);
                bars.setAppearanceLightNavigationBars(darkIcons);
            }
            if (options.has("hidden")) {
                if (options.optBoolean("hidden", false)) bars.hide(WindowInsetsCompat.Type.statusBars());
                else bars.show(WindowInsetsCompat.Type.statusBars());
            }
        } catch (Exception e) {
            Log.e(TAG, "the system bars could not be set", e);
        }
    }

    /**
     * The page container's ground, seen only in its padding (the bars'
     * room): the status bar's color across its top padding, the navigation
     * bar's everywhere else — under the navigation bar at the foot, or at a
     * side when the phone lies sideways. Drawn again as the padding changes
     * (the status bar hidden or shown, the phone turned).
     */
    private static final class Ground extends Drawable implements View.OnLayoutChangeListener {
        private final View container;
        private final Paint paint = new Paint();
        private int status = Color.TRANSPARENT;
        private int navigation = Color.TRANSPARENT;

        private Ground(View container) {
            this.container = container;
        }

        /** The container's ground, laid under it at its first use; none without the container. */
        static Ground under(View container) {
            if (container == null) return null;
            if (container.getBackground() instanceof Ground) return (Ground) container.getBackground();
            Ground ground = new Ground(container);
            container.setBackground(ground);
            container.addOnLayoutChangeListener(ground);
            return ground;
        }

        @Override
        public void onLayoutChange(View view, int left, int top, int right, int bottom,
                int oldLeft, int oldTop, int oldRight, int oldBottom) {
            invalidateSelf();
        }

        @Override
        public void draw(Canvas canvas) {
            Rect bounds = getBounds();
            paint.setColor(navigation);
            canvas.drawRect(bounds, paint);
            paint.setColor(status);
            canvas.drawRect(bounds.left, bounds.top, bounds.right, bounds.top + container.getPaddingTop(), paint);
        }

        @Override
        public void setAlpha(int alpha) {}

        @Override
        public void setColorFilter(ColorFilter filter) {}

        @Override
        public int getOpacity() {
            return PixelFormat.TRANSLUCENT;
        }
    }
}
