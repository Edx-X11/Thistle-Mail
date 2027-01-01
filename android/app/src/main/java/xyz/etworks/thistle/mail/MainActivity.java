package xyz.etworks.thistle.mail;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.ContentValues;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Message;
import android.provider.MediaStore;
import android.util.Base64;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.CookieManager;
import android.webkit.JavascriptInterface;
import android.webkit.URLUtil;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.Toast;
import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import org.json.JSONObject;

public final class MainActivity extends Activity {
    static volatile boolean visible;
    private static long gone; // when the web viewer last stopped
    private WebView web;
    private FrameLayout box;
    private String home = "";
    private ValueCallback<Uri[]> files;

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        box = new FrameLayout(this);
        web = new WebView(this);
        web.setBackgroundColor(Color.TRANSPARENT);
        box.setBackgroundColor(getColor(R.color.deep));
        box.addView(web);
        setContentView(box);
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            box.setOnApplyWindowInsetsListener((v, i) -> { // keep clear of the bars, the camera and the keyboard
                android.graphics.Insets s = i.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(s.left, s.top, s.right, s.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        if (Build.VERSION.SDK_INT >= 33) getOnBackInvokedDispatcher().registerOnBackInvokedCallback(0, this::back);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setSupportMultipleWindows(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setMediaPlaybackRequiresUserGesture(false);
        s.setTextZoom((int) (getResources().getConfiguration().fontScale * 100));
        web.addJavascriptInterface(new Bridge(), "ThistleShell");
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) { return leave(r.getUrl().toString()); }
            @Override public boolean onRenderProcessGone(WebView v, android.webkit.RenderProcessGoneDetail d) { // the phone wanted its memory back, or the viewer crashed or was updated. Unhandled, that would close the whole app
                android.util.Log.w("ThistleMail", "The web viewer stopped. Crashed: " + d.didCrash());
                long now = android.os.SystemClock.elapsedRealtime(), before = gone;
                gone = now;
                if (before != 0 && now - before < 5000) return false; // it keeps happening, so let the app close
                box.removeView(v);
                v.destroy();
                recreate();
                return true;
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            @Override public boolean onCreateWindow(WebView v, boolean dialog, boolean tapped, Message m) { // a link that wants a new window
                WebView t = new WebView(MainActivity.this);
                t.setWebViewClient(new WebViewClient() {
                    @Override public boolean shouldOverrideUrlLoading(WebView w, WebResourceRequest r) { leave(r.getUrl().toString()); w.destroy(); return true; }
                });
                ((WebView.WebViewTransport) m.obj).setWebView(t);
                m.sendToTarget();
                return true;
            }
            @Override public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> f, FileChooserParams p) {
                if (files != null) files.onReceiveValue(null);
                files = f;
                Intent i = new Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*").putExtra(Intent.EXTRA_ALLOW_MULTIPLE, p.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE);
                try { startActivityForResult(i, 1); } catch (ActivityNotFoundException e) { files = null; return false; }
                return true;
            }
        });
        web.setDownloadListener((u, agent, disposition, type, size) -> {
            if (u.startsWith("blob:")) web.evaluateJavascript("(async()=>{const b=await(await fetch(" + JSONObject.quote(u) + ")).blob(),r=new FileReader();r.onload=()=>ThistleShell.post(JSON.stringify({op:'save',name:'attachment',data:r.result.split(',')[1]}));r.readAsDataURL(b)})()", null);
            else if (u.startsWith(home)) new Thread(() -> {
                try {
                    HttpURLConnection c = (HttpURLConnection) new URL(u).openConnection();
                    c.setRequestProperty("Cookie", CookieManager.getInstance().getCookie(u));
                    if (c.getResponseCode() != 200) throw new Exception("it couldn't be fetched");
                    keep(name(disposition, u), c.getInputStream());
                } catch (Exception e) { say("Not saved: " + e.getMessage()); }
            }).start();
        });
        if (old()) {
            new AlertDialog.Builder(this).setTitle("Your phone's web viewer is too old").setMessage("Thistle Mail shows its pages with Android System WebView, and this phone's one needs an update. Update it in the Play Store, then open Thistle Mail again.")
                .setPositiveButton("Update", (d, w) -> { try { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse("market://details?id=com.google.android.webview"))); } catch (ActivityNotFoundException e) { leave("https://play.google.com/store/apps/details?id=com.google.android.webview"); } finish(); })
                .setNegativeButton("Close", (d, w) -> finish()).setCancelable(false).show();
            return;
        }
        Watcher.plan(this);
        new Thread(() -> {
            try {
                String u = Core.open(this);
                home = u.substring(0, u.indexOf('?'));
                link(getIntent());
                runOnUiThread(() -> web.loadUrl(u));
            } catch (Exception e) {
                runOnUiThread(() -> new AlertDialog.Builder(this).setTitle("Thistle Mail couldn't start").setMessage(e.getMessage()).setPositiveButton("Close", (d, w) -> finish()).show());
            }
        }).start();
    }

    /** The page needs a WebView from 2023 or later. Phones get newer ones from the Play Store, whatever their Android. */
    private static boolean old() {
        android.content.pm.PackageInfo p = WebView.getCurrentWebViewPackage();
        try { return p == null || Integer.parseInt(p.versionName.split("\\.")[0]) < 111; } catch (NumberFormatException e) { return false; }
    }

    /** Links go to the phone's browser; only our own page stays here. */
    private boolean leave(String u) {
        if (!home.isEmpty() && u.startsWith(home) || u.startsWith("about:")) return false;
        if (u.startsWith("mailto:")) { new Thread(() -> Core.mailto(u)).start(); return true; }
        if (u.startsWith("https:") || u.startsWith("http:") || u.startsWith("tel:")) {
            Intent i = new Intent(u.startsWith("tel:") ? Intent.ACTION_DIAL : Intent.ACTION_VIEW, Uri.parse(u)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            Intent proton = u.startsWith("https://mail.proton.me/") ? getPackageManager().getLaunchIntentForPackage("ch.protonmail.android") : null; // its own app, when that's here
            if (proton != null) { startActivity(proton); return true; }
            try { // Thistle first, when it's installed
                if (!u.startsWith("tel:")) startActivity(new Intent(i).setPackage("xyz.etworks.thistle")); else startActivity(i);
            } catch (ActivityNotFoundException e) { try { startActivity(i); } catch (ActivityNotFoundException x) { say("Nothing on this phone opens that link."); } }
        }
        return true;
    }

    private void link(Intent i) {
        if (i == null) return;
        if (i.getData() != null && "mailto".equals(i.getScheme())) Core.mailto(i.getDataString());
        else if (Intent.ACTION_SEND.equals(i.getAction()) && i.getStringExtra(Intent.EXTRA_TEXT) != null) {
            String s = i.getStringExtra(Intent.EXTRA_SUBJECT);
            Core.mailto("mailto:?subject=" + Uri.encode(s == null ? "" : s) + "&body=" + Uri.encode(i.getStringExtra(Intent.EXTRA_TEXT)));
        }
    }

    @Override protected void onNewIntent(Intent i) { super.onNewIntent(i); new Thread(() -> link(i)).start(); }

    @Override protected void onActivityResult(int code, int result, Intent d) {
        if (code != 1 || files == null) return;
        Uri[] out = null;
        if (result == RESULT_OK && d != null) {
            if (d.getClipData() != null) { out = new Uri[d.getClipData().getItemCount()]; for (int i = 0; i < out.length; i++) out[i] = d.getClipData().getItemAt(i).getUri(); }
            else if (d.getData() != null) out = new Uri[] { d.getData() };
        }
        files.onReceiveValue(out);
        files = null;
    }

    private void back() { web.evaluateJavascript("typeof goBack === 'function' && goBack()", r -> { if (!"true".equals(r)) moveTaskToBack(true); }); }
    @SuppressWarnings("deprecation") @Override public void onBackPressed() { back(); }

    @Override protected void onStart() {
        super.onStart();
        visible = true;
        if (!home.isEmpty()) new Thread(() -> { // the system may have closed our port while we slept
            try {
                String u = new JSONObject(Core.wake()).getString("url");
                if (!u.startsWith(home)) { home = u.substring(0, u.indexOf('?')); runOnUiThread(() -> web.loadUrl(u)); }
            } catch (Exception ignored) { }
        }).start();
    }
    @Override protected void onStop() { super.onStop(); visible = false; }

    private void say(String s) { runOnUiThread(() -> Toast.makeText(this, s, Toast.LENGTH_LONG).show()); }

    private static String name(String disposition, String u) {
        String n = null;
        if (disposition != null) for (String p : disposition.split(";")) { p = p.trim(); if (p.startsWith("filename*=")) { int q = p.lastIndexOf('\''); n = Uri.decode(p.substring(q + 1)); } else if (n == null && p.startsWith("filename=")) n = p.substring(9).replace("\"", ""); }
        return n == null || n.isEmpty() ? URLUtil.guessFileName(u, disposition, null) : n;
    }

    /** Puts a file in Downloads. */
    private void keep(String name, InputStream in) throws Exception {
        name = name.replaceAll("[/\\\\:*?\"<>|\\p{Cntrl}]", "_");
        OutputStream out;
        if (Build.VERSION.SDK_INT >= 29) {
            ContentValues v = new ContentValues();
            v.put(MediaStore.Downloads.DISPLAY_NAME, name);
            v.put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS);
            out = getContentResolver().openOutputStream(getContentResolver().insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, v));
        } else {
            File d = getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS), f = new File(d, name);
            for (int i = 2; f.exists(); i++) f = new File(d, i + " " + name);
            out = new FileOutputStream(f);
        }
        try (InputStream a = in; OutputStream b = out) { byte[] x = new byte[65536]; for (int n; (n = a.read(x)) > 0; ) b.write(x, 0, n); }
        say("Saved " + name + " in Downloads.");
    }

    private final class Bridge {
        @JavascriptInterface public void post(String text) {
            try {
                JSONObject m = new JSONObject(text);
                switch (m.getString("op")) {
                    case "notify": Notes.show(MainActivity.this, m.optString("title"), m.optString("text")); break;
                    case "save": keep(m.optString("name", "attachment"), new ByteArrayInputStream(Base64.decode(m.getString("data"), Base64.DEFAULT))); break;
                    case "install": new Thread(() -> { try { Fresh.install(MainActivity.this); } catch (Exception e) { say("Not updated: " + e.getMessage()); } }).start(); break;
                    case "ask-notify": if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) requestPermissions(new String[] { Manifest.permission.POST_NOTIFICATIONS }, 2); break;
                    case "theme": int c = Color.parseColor(m.getString("bg")); boolean light = !m.getBoolean("dark"); runOnUiThread(() -> {
                        box.setBackgroundColor(c);
                        View d = getWindow().getDecorView();
                        int f = View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
                        d.setSystemUiVisibility(light ? d.getSystemUiVisibility() | f : d.getSystemUiVisibility() & ~f);
                    }); break;
                    default: break;
                }
            } catch (Exception e) { android.util.Log.w("ThistleMail", "From the page: " + e.getMessage()); }
        }
    }
}
