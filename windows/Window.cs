// Thistle Mail's window on Windows: WebView2 around the same program you get in the terminal, which does all the work.
// Built with the compiler that comes with Windows, so this keeps to C# 5.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

[assembly: AssemblyTitle("Thistle Mail")]
[assembly: AssemblyProduct("Thistle Mail")]
[assembly: AssemblyCompany("RBIndustries")]
[assembly: AssemblyCopyright("Made by Maddie/Matta (E_DX). MPL 2.0.")]

static class Program {
    [DllImport("user32.dll")] static extern bool SetProcessDpiAwarenessContext(IntPtr c);
    [STAThread] static void Main(string[] args) {
        try { SetProcessDpiAwarenessContext(new IntPtr(-4)); } catch (EntryPointNotFoundException) { }
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        string link = args.Length > 0 && args[0].StartsWith("mailto:", StringComparison.OrdinalIgnoreCase) ? args[0] : null;
        try { CoreWebView2Environment.GetAvailableBrowserVersionString(); }
        catch (Exception) { MailWindow.Tool(link == null ? "--browser" : "--browser " + MailWindow.Quote(link)); return; } // no WebView2 here: use the browser
        var w = new MailWindow(link);
        if (w.Begin()) Application.Run(w);
    }
}

sealed class MailWindow : Form {
    readonly WebView2 web = new WebView2 { Dock = DockStyle.Fill, DefaultBackgroundColor = Color.FromArgb(15, 8, 12) };
    readonly NotifyIcon tray = new NotifyIcon();
    readonly JavaScriptSerializer json = new JavaScriptSerializer();
    readonly string link;
    Process engine;
    string home = "";
    bool leaving;

    static string Here { get { return Path.GetDirectoryName(Application.ExecutablePath); } }
    static string Exe { get { return Path.Combine(Here, "thistle-mail.exe"); } }

    /// Quotes one argument the way Windows programs read them back.
    public static string Quote(string s) {
        var b = new StringBuilder("\"");
        int slashes = 0;
        foreach (char c in s) {
            if (c == '\\') { slashes++; continue; }
            b.Append('\\', c == '"' ? slashes * 2 + 1 : slashes);
            slashes = 0;
            b.Append(c);
        }
        return b.Append('\\', slashes * 2).Append('"').ToString();
    }
    public static void Tool(string a) { Process.Start(new ProcessStartInfo(Exe, a) { UseShellExecute = false, CreateNoWindow = true }); }

    public MailWindow(string mailto) {
        link = mailto;
        Text = "Thistle Mail";
        Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath);
        BackColor = Color.FromArgb(15, 8, 12);
        AutoScaleMode = AutoScaleMode.Dpi;
        ClientSize = new Size(1240, 800);
        MinimumSize = new Size(400, 500);
        StartPosition = FormStartPosition.CenterScreen;
        Controls.Add(web);
        tray.Icon = Icon;
        tray.Text = "Thistle Mail";
        tray.BalloonTipClicked += delegate { Forward(); };
        FormClosing += delegate { leaving = true; tray.Visible = false; try { engine.StandardInput.Close(); } catch (Exception) { } }; // it sends what's on its way, then ends by itself
    }

    /// Starts the engine. False when Thistle Mail is open already: that window comes forward instead.
    public bool Begin() {
        engine = new Process { StartInfo = new ProcessStartInfo(Exe, "--serve") { UseShellExecute = false, CreateNoWindow = true, RedirectStandardInput = true, RedirectStandardOutput = true, RedirectStandardError = true, StandardOutputEncoding = Encoding.UTF8, StandardErrorEncoding = Encoding.UTF8 } };
        engine.Start();
        string first = engine.StandardOutput.ReadLine();
        if (first == null) { MessageBox.Show(engine.StandardError.ReadToEnd(), "Thistle Mail couldn't start", MessageBoxButtons.OK, MessageBoxIcon.Error); return false; }
        var m = json.Deserialize<Dictionary<string, object>>(first);
        if (m.ContainsKey("already")) { if (link != null) Tool(Quote(link)); return false; }
        string url = (string)m["url"];
        home = url.Substring(0, url.IndexOf('?'));
        engine.BeginErrorReadLine();
        Load += async delegate { await Open(url); };
        return true;
    }

    async Task Open(string url) {
        try {
            var env = await CoreWebView2Environment.CreateAsync(null, Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Thistle Mail", "window"), null);
            await web.EnsureCoreWebView2Async(env);
        } catch (Exception e) { leaving = true; MessageBox.Show(this, e.Message, "Thistle Mail couldn't open its window"); Close(); return; }
        new System.Threading.Thread(Listen) { IsBackground = true }.Start();
        CoreWebView2 c = web.CoreWebView2;
        c.Settings.AreDevToolsEnabled = false;
        c.Settings.IsStatusBarEnabled = false;
        c.Settings.IsPasswordAutosaveEnabled = false;
        c.Settings.IsGeneralAutofillEnabled = false;
        c.Settings.AreBrowserAcceleratorKeysEnabled = false;
        c.NewWindowRequested += delegate(object o, CoreWebView2NewWindowRequestedEventArgs e) { e.Handled = true; Leave(e.Uri); };
        c.NavigationStarting += delegate(object o, CoreWebView2NavigationStartingEventArgs e) { if (!e.Uri.StartsWith(home)) { e.Cancel = true; Leave(e.Uri); } };
        c.PermissionRequested += delegate(object o, CoreWebView2PermissionRequestedEventArgs e) { if (!e.Uri.StartsWith(home)) e.State = CoreWebView2PermissionState.Deny; };
        c.WebMessageReceived += delegate(object o, CoreWebView2WebMessageReceivedEventArgs e) { if (e.Source.StartsWith(home)) Said(json.Deserialize<Dictionary<string, object>>(e.WebMessageAsJson)); };
        c.Navigate(url);
        if (link != null) Tool(Quote(link));
    }

    /// Hears what the engine says until it ends. The first line was read already, so this has to go on reading the same way.
    void Listen() {
        string l;
        while ((l = engine.StandardOutput.ReadLine()) != null) {
            if (l.Contains("\"show\"") && !leaving) BeginInvoke(new Action(Forward));
            if (l.Contains("\"quit\"") && !leaving) BeginInvoke(new Action(Close)); // to start again, updated
        }
        if (!leaving && IsHandleCreated) BeginInvoke(new Action(delegate { if (leaving) return; leaving = true; MessageBox.Show(this, "Its engine stopped. Your mail is safe with your provider.", "Thistle Mail couldn't go on"); Close(); }));
    }

    static void Leave(string u) {
        if (u.StartsWith("mailto:")) Tool(Quote(u));
        else if (u.StartsWith("https:") || u.StartsWith("http:") || u.StartsWith("tel:")) Tool("open " + Quote(u));
    }

    void Said(Dictionary<string, object> m) {
        switch (m["op"] as string) {
            case "notify":
                tray.Visible = true;
                tray.ShowBalloonTip(8000, Short(m["title"], 60), Short(m["text"], 240), ToolTipIcon.None);
                break;
            case "badge": int n = Convert.ToInt32(m["n"]); Text = n > 0 ? "Thistle Mail (" + n + ")" : "Thistle Mail"; break;
            case "theme":
                BackColor = ColorTranslator.FromHtml((string)m["bg"]);
                int dark = (bool)m["dark"] ? 1 : 0;
                DwmSetWindowAttribute(Handle, 20, ref dark, 4);
                break;
        }
    }
    [DllImport("dwmapi.dll")] static extern int DwmSetWindowAttribute(IntPtr w, int what, ref int v, int size);
    static string Short(object o, int n) { string s = Convert.ToString(o); if (s.Length == 0) s = " "; return s.Length > n ? s.Substring(0, n - 1) + "\u2026" : s; }
    void Forward() { if (WindowState == FormWindowState.Minimized) WindowState = FormWindowState.Normal; Show(); Activate(); }
}
