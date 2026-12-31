package xyz.etworks.thistle.mail;

import android.content.Context;
import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.io.File;
import java.security.KeyStore;
import java.security.SecureRandom;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;
import org.json.JSONObject;

/** The mail engine, written in Go. Everything in it runs on this phone. */
final class Core {
    static { System.loadLibrary("tm"); }

    private static native String start(String folder, String key, String platform);
    static native String wake();
    static native String check();
    static native void mailto(String link);

    /** Opens the mail and gives the address of its page. */
    static synchronized String open(Context c) throws Exception {
        JSONObject r = new JSONObject(start(new File(c.getFilesDir(), "mail").getPath(), Base64.encodeToString(key(c), Base64.NO_WRAP), "android"));
        if (r.has("error")) throw new Exception(r.getString("error"));
        return r.getString("url");
    }

    /** The storage key, itself locked with one that never leaves the phone's Keystore. */
    private static byte[] key(Context c) throws Exception {
        SharedPreferences p = c.getSharedPreferences("key", Context.MODE_PRIVATE);
        KeyStore s = KeyStore.getInstance("AndroidKeyStore");
        s.load(null);
        SecretKey k = (SecretKey) s.getKey("mail", null);
        String box = p.getString("box", null), iv = p.getString("iv", null);
        Cipher a = Cipher.getInstance("AES/GCM/NoPadding");
        if (box != null) {
            if (k == null) throw new Exception("this phone's Keystore has lost the key to your saved mail. Clear the app's storage and add your accounts again");
            a.init(Cipher.DECRYPT_MODE, k, new GCMParameterSpec(128, Base64.decode(iv, Base64.NO_WRAP)));
            return a.doFinal(Base64.decode(box, Base64.NO_WRAP));
        }
        KeyGenerator g = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore");
        g.init(new KeyGenParameterSpec.Builder("mail", KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT).setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).setKeySize(256).build());
        k = g.generateKey();
        byte[] made = new byte[32];
        new SecureRandom().nextBytes(made);
        a.init(Cipher.ENCRYPT_MODE, k);
        if (!p.edit().putString("box", Base64.encodeToString(a.doFinal(made), Base64.NO_WRAP)).putString("iv", Base64.encodeToString(a.getIV(), Base64.NO_WRAP)).commit()) throw new Exception("the key couldn't be saved");
        return made;
    }
}
