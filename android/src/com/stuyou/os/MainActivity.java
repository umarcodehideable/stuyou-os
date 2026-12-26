// Stuyou OS for Android. Licence: GPL-3.0-or-later
package com.stuyou.os;

import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.os.Message;
import android.webkit.JsPromptResult;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;

public class MainActivity extends Activity {
    /** The page is inside the app. It uses the website's address, so Cloud works the same way. */
    private static final String HOST = "stuyou-os.vercel.app";
    private static final String HOME = "https://" + HOST + "/";
    private static final int PICK = 1, SAVE = 2;

    private WebView web;
    private ValueCallback<Uri[]> picking;
    private String saving;
    private File page; // a newer page that was downloaded, or null for the one inside the app

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        final Updates updates = new Updates(this);
        page = updates.newest();
        if (state == null) new Thread(updates::check).start();
        web = new WebView(this);
        web.setBackgroundColor(0xFF06282F);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setUseWideViewPort(true);
        s.setSupportZoom(false);
        s.setTextZoom(100);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setSupportMultipleWindows(true);
        s.setJavaScriptCanOpenWindowsAutomatically(false);
        web.setWebViewClient(new Pages());
        web.setWebChromeClient(new Windows());
        setContentView(web);
        web.loadUrl(HOME);
    }

    private static boolean ours(Uri u) {
        return u != null && "https".equals(u.getScheme()) && HOST.equals(u.getHost());
    }

    /** Opens a website in the phone's own browser. */
    private void outside(Uri u) {
        if (u == null || !("https".equals(u.getScheme()) || "http".equals(u.getScheme()))) return;
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, u).addCategory(Intent.CATEGORY_BROWSABLE));
        } catch (ActivityNotFoundException e) {
            say("There is no browser on this phone.");
        }
    }

    private void say(String text) {
        Toast.makeText(this, text, Toast.LENGTH_LONG).show();
    }

    private class Pages extends WebViewClient {
        @Override
        public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) {
            Uri u = r.getUrl();
            if (!ours(u) || !("/".equals(u.getPath()) || "/index.html".equals(u.getPath()))) return null;
            try {
                return new WebResourceResponse("text/html", "utf-8", page != null ? new FileInputStream(page) : getAssets().open("index.html"));
            } catch (IOException e) {
                return null;
            }
        }

        @Override
        public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
            if (!r.isForMainFrame() || ours(r.getUrl())) return false;
            outside(r.getUrl());
            return true;
        }

        @Override
        public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
            recreate();
            return true;
        }
    }

    private class Windows extends WebChromeClient {
        /** Pop-ups and links to a new tab go to the phone's browser. */
        @Override
        public boolean onCreateWindow(WebView v, boolean dialog, boolean tapped, Message result) {
            if (!tapped) return false;
            final WebView catcher = new WebView(MainActivity.this);
            catcher.setWebViewClient(new WebViewClient() {
                private boolean done;

                @Override
                public boolean shouldOverrideUrlLoading(WebView w, WebResourceRequest r) {
                    if (!done) {
                        done = true;
                        outside(r.getUrl());
                        w.post(w::destroy);
                    }
                    return true;
                }
            });
            ((WebView.WebViewTransport) result.obj).setWebView(catcher);
            result.sendToTarget();
            return true;
        }

        @Override
        public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> done, FileChooserParams p) {
            if (picking != null) picking.onReceiveValue(null);
            picking = done;
            Intent i = new Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*");
            i.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, p.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE);
            try {
                startActivityForResult(i, PICK);
            } catch (ActivityNotFoundException e) {
                picking = null;
                return false;
            }
            return true;
        }

        /** Stuyou OS asks to save a file this way. Other websites inside it cannot. */
        @Override
        public boolean onJsPrompt(WebView v, String url, String message, String text, JsPromptResult result) {
            if (message == null || !message.startsWith("stuyou-save:")) return false;
            result.cancel();
            if (url == null || !ours(Uri.parse(url)) || text == null) return true;
            saving = text;
            Intent i = new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                    .setType("application/octet-stream").putExtra(Intent.EXTRA_TITLE, message.substring(12));
            try {
                startActivityForResult(i, SAVE);
            } catch (ActivityNotFoundException e) {
                say("This phone cannot save files.");
            }
            return true;
        }
    }

    @Override
    protected void onActivityResult(int request, int code, Intent data) {
        super.onActivityResult(request, code, data);
        if (request == PICK && picking != null) {
            Uri[] files = null;
            if (code == RESULT_OK && data != null) {
                if (data.getClipData() != null) {
                    files = new Uri[data.getClipData().getItemCount()];
                    for (int i = 0; i < files.length; i++) files[i] = data.getClipData().getItemAt(i).getUri();
                } else if (data.getData() != null) {
                    files = new Uri[] {data.getData()};
                }
            }
            picking.onReceiveValue(files);
            picking = null;
        } else if (request == SAVE) {
            String text = saving;
            saving = null;
            if (code != RESULT_OK || data == null || data.getData() == null || text == null) return;
            try (OutputStream o = getContentResolver().openOutputStream(data.getData())) {
                if (o == null) throw new IOException();
                o.write(text.getBytes(StandardCharsets.UTF_8));
                say("Saved.");
            } catch (IOException | SecurityException e) {
                say("The file could not be saved.");
            }
        }
    }

    @Override
    @SuppressWarnings("deprecation")
    public void onBackPressed() {
        web.evaluateJavascript("window.stuyouBack?stuyouBack():false", closed -> {
            if (!"true".equals(closed)) moveTaskToBack(true);
        });
    }

    @Override
    protected void onPause() {
        web.onPause();
        super.onPause();
    }

    @Override
    protected void onResume() {
        super.onResume();
        web.onResume();
    }

    @Override
    protected void onDestroy() {
        web.destroy();
        super.onDestroy();
    }
}
