package xyz.etworks.thistle.mail;

import android.app.job.JobInfo;
import android.app.job.JobParameters;
import android.app.job.JobScheduler;
import android.app.job.JobService;
import android.content.ComponentName;
import android.content.Context;
import org.json.JSONArray;
import org.json.JSONObject;

/** Looks for mail every quarter of an hour while the app is shut. Android decides the exact moment. */
public final class Watcher extends JobService {
    static void plan(Context c) {
        JobScheduler s = c.getSystemService(JobScheduler.class);
        if (s.getPendingJob(1) == null) s.schedule(new JobInfo.Builder(1, new ComponentName(c, Watcher.class)).setPeriodic(15 * 60 * 1000).setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPersisted(true).build());
    }

    @Override public boolean onStartJob(JobParameters p) {
        if (MainActivity.visible) return false;
        new Thread(() -> {
            try {
                Core.open(this);
                JSONArray l = new JSONArray(Core.check());
                if (l.length() > 3) Notes.show(this, "Thistle Mail", "You have " + l.length() + " new messages.");
                else for (int i = 0; i < l.length(); i++) {
                    JSONObject m = l.getJSONObject(i), f = m.getJSONObject("from");
                    String who = f.optString("name"), what = m.optString("subject");
                    Notes.show(this, who.isEmpty() ? f.optString("email") : who, what.isEmpty() ? "No subject" : what);
                }
            } catch (Exception e) { android.util.Log.w("ThistleMail", "Background check: " + e.getMessage()); }
            Fresh.quietly(this);
            jobFinished(p, false);
        }).start();
        return true;
    }

    @Override public boolean onStopJob(JobParameters p) { return false; }
}
