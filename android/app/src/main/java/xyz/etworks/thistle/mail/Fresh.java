package xyz.etworks.thistle.mail;

import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageInstaller;
import android.os.Build;
import android.widget.Toast;
import java.io.File;
import java.io.FileInputStream;
import java.io.InputStream;
import java.io.OutputStream;

/** Hands a fetched update to Android. Android only takes one signed with the same key as this app, and asks the first time. */
public final class Fresh extends BroadcastReceiver {
    private static File file(Context c) { return new File(c.getFilesDir(), "mail/update/update.apk"); }

    static synchronized void install(Context c) throws Exception {
        File f = file(c);
        if (!f.exists()) throw new Exception("there's no update waiting");
        PackageInstaller all = c.getPackageManager().getPackageInstaller();
        for (PackageInstaller.SessionInfo i : all.getMySessions()) all.abandonSession(i.getSessionId()); // one left open from before
        PackageInstaller.SessionParams p = new PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL);
        p.setAppPackageName(c.getPackageName());
        p.setSize(f.length());
        if (Build.VERSION.SDK_INT >= 31) p.setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED);
        int id = all.createSession(p);
        try (PackageInstaller.Session s = all.openSession(id)) {
            try (InputStream in = new FileInputStream(f); OutputStream out = s.openWrite("mail", 0, f.length())) {
                byte[] b = new byte[65536];
                for (int n; (n = in.read(b)) > 0; ) out.write(b, 0, n);
                s.fsync(out);
            }
            int flags = PendingIntent.FLAG_UPDATE_CURRENT | (Build.VERSION.SDK_INT >= 31 ? PendingIntent.FLAG_MUTABLE : 0); // Android writes its answer into it
            s.commit(PendingIntent.getBroadcast(c, 7, new Intent(c, Fresh.class), flags).getIntentSender());
        }
    }

    /** While nobody is looking, and only when Android has been told this app may: once for each download. */
    static void quietly(Context c) {
        File f = file(c);
        long when = f.lastModified();
        android.content.SharedPreferences p = c.getSharedPreferences("update", Context.MODE_PRIVATE);
        if (Build.VERSION.SDK_INT < 31 || when == 0 || MainActivity.visible || p.getLong("tried", 0) == when || !c.getPackageManager().canRequestPackageInstalls()) return;
        p.edit().putLong("tried", when).commit();
        try { install(c); } catch (Exception e) { android.util.Log.w("ThistleMail", "Update: " + e.getMessage()); }
    }

    @SuppressWarnings("deprecation") @Override public void onReceive(Context c, Intent i) {
        int s = i.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE);
        if (s == PackageInstaller.STATUS_PENDING_USER_ACTION) {
            Intent ask = i.getParcelableExtra(Intent.EXTRA_INTENT);
            if (ask != null && MainActivity.visible) c.startActivity(ask.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));
        } else if (s != PackageInstaller.STATUS_SUCCESS && s != PackageInstaller.STATUS_FAILURE_ABORTED) {
            String why = i.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE);
            android.util.Log.w("ThistleMail", "Update: " + why);
            if (MainActivity.visible) Toast.makeText(c, s == PackageInstaller.STATUS_FAILURE_CONFLICT || s == PackageInstaller.STATUS_FAILURE_INCOMPATIBLE ? "This update is signed differently, so Android won't put it over this one." : "Android didn't take the update.", Toast.LENGTH_LONG).show();
        }
    }
}
