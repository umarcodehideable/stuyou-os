// Licence: GPL-3.0-or-later
package com.stuyou.os;

import android.content.Context;
import android.util.Base64;
import android.util.Log;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.math.BigInteger;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.KeyFactory;
import java.security.MessageDigest;
import java.security.Signature;
import java.security.spec.X509EncodedKeySpec;
import org.json.JSONObject;

/**
 * Keeps the Stuyou OS page new. It downloads the newest page from Stuyou's website, and the app
 * uses it the next time it starts. A page is used only if Stuyou's private key signed it.
 * Apps built without update_key.pem never update themselves.
 */
class Updates {
    private static final String SITE = "https://stuyou-os.vercel.app/apps/stuyou-os/";
    private final Context app;

    Updates(Context c) {
        app = c.getApplicationContext();
    }

    /** Turns 1.2.3 into one number. Anything else is 0. */
    private static long number(String v) {
        if (v == null || !v.matches("\\d{1,3}\\.\\d{1,3}\\.\\d{1,3}")) return 0;
        String[] p = v.split("\\.");
        return Long.parseLong(p[0]) * 1000000 + Long.parseLong(p[1]) * 1000 + Long.parseLong(p[2]);
    }

    private long built() {
        try {
            return number(app.getPackageManager().getPackageInfo(app.getPackageName(), 0).versionName);
        } catch (Exception e) {
            return Long.MAX_VALUE;
        }
    }

    private static long number(File f) {
        String n = f.getName();
        return n.startsWith("page-") && n.endsWith(".html") ? number(n.substring(5, n.length() - 5)) : 0;
    }

    /** The newest downloaded page, or null when the one inside the app is the newest. */
    File newest() {
        File best = null;
        long most = built();
        File[] all = app.getFilesDir().listFiles();
        if (all == null) return null;
        for (File f : all) {
            if (number(f) > most) {
                most = number(f);
                best = f;
            }
        }
        for (File f : all) if (number(f) > 0 && !f.equals(best)) f.delete();
        return best;
    }

    void check() {
        try {
            byte[] key = read(app.getAssets().open("update_key.pem"), 10000);
            JSONObject box = new JSONObject(new String(get("update.json", 10000), StandardCharsets.UTF_8));
            String data = box.getString("data");
            String pem = new String(key, StandardCharsets.US_ASCII).replaceAll("-----[A-Z ]+-----|\\s", "");
            Signature s = Signature.getInstance("SHA256withRSA");
            s.initVerify(KeyFactory.getInstance("RSA").generatePublic(new X509EncodedKeySpec(Base64.decode(pem, 0))));
            s.update(("stuyou-os-update\n" + data).getBytes(StandardCharsets.UTF_8));
            if (!s.verify(Base64.decode(box.getString("sig"), 0))) throw new IOException("not signed by Stuyou");

            JSONObject d = new JSONObject(data);
            String version = d.getString("version");
            File have = newest();
            if (number(version) <= (have == null ? built() : number(have))) return;
            byte[] page = get("phone-page.txt", 5000000);
            byte[] sum = MessageDigest.getInstance("SHA-256").digest(page);
            if (!String.format("%064x", new BigInteger(1, sum)).equals(d.getJSONObject("page").getString("sha256"))) {
                throw new IOException("damaged download");
            }
            File fresh = new File(app.getFilesDir(), "download.tmp");
            try (FileOutputStream o = new FileOutputStream(fresh)) {
                o.write(page);
                o.getFD().sync();
            }
            if (!fresh.renameTo(new File(app.getFilesDir(), "page-" + version + ".html"))) throw new IOException("not saved");
            Log.i("StuyouOS", "Version " + version + " is ready for the next start");
        } catch (Exception e) {
            Log.i("StuyouOS", "No update: " + e);
        }
    }

    private static byte[] get(String name, int limit) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(SITE + name).openConnection();
        c.setConnectTimeout(20000);
        c.setReadTimeout(30000);
        c.setUseCaches(false);
        try {
            if (c.getResponseCode() != 200) throw new IOException("error " + c.getResponseCode());
            return read(c.getInputStream(), limit);
        } finally {
            c.disconnect();
        }
    }

    private static byte[] read(InputStream from, int limit) throws IOException {
        try (InputStream in = from) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            byte[] b = new byte[16384];
            for (int n; (n = in.read(b)) > 0; ) {
                out.write(b, 0, n);
                if (out.size() > limit) throw new IOException("too big");
            }
            return out.toByteArray();
        }
    }
}
