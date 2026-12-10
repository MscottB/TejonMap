# Vigia de diagnostico para el bloqueo de la barra de tareas. No modifica nada: solo observa.
# No instala hooks (sondea el estado cada 50 ms), asi que no puede causar el problema que mide.
# Uso:   powershell -ExecutionPolicy Bypass -File taskbar-watch.ps1
# Cuando la barra se trabe: sigue haciendo clic en ella (3 clics sin efecto disparan una FOTO sola)
# o Alt+Tab a esta ventana y presiona una tecla para forzar una FOTO con la etiqueta MARCA.
# Solo ASCII a proposito: Windows PowerShell 5.1 lee .ps1 sin BOM como ANSI.
#
# Lineas de estado (solo se escriben cuando algo cambia):
#   foco           proceso(pid)/clase de la ventana en primer plano
#   captura        ventana que retiene la captura del mouse ("-" = nadie)
#   flags          estado modal del hilo en primer plano: 0x2 moviendo/redimensionando,
#                  0x4 menu abierto, 0x8 menu de sistema, 0x10 menu emergente
#   flagsBarra     lo mismo, pero del hilo de la barra de tareas
#   sobreBarra     ventana que recibiria los clics en 3 puntos de la barra (lo normal: solo explorer)
#   botonRetenido  True si el boton izquierdo lleva mas de 2 s abajo (arrastre atascado)
# Lineas CLIC: posicion de cada clic izquierdo y la ventana exacta que lo recibio.
# FOTO: estado + CPU por proceso + ventanas colgadas + ventanas que cubren la barra (orden Z, de arriba a abajo).

Add-Type @'
using System; using System.Text; using System.Collections.Generic; using System.Diagnostics; using System.Runtime.InteropServices;
public static class TbWatch {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [StructLayout(LayoutKind.Sequential)] public struct POINT { public int X, Y; }
  [StructLayout(LayoutKind.Sequential)] public struct GTI {
    public int cb, flags; public IntPtr active, focus, capture, menuOwner, moveSize, caret; public RECT rc; }
  delegate bool EnumProc(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] static extern bool GetGUIThreadInfo(uint tid, ref GTI g);
  [DllImport("user32.dll")] static extern IntPtr WindowFromPoint(POINT p);
  [DllImport("user32.dll")] static extern IntPtr GetAncestor(IntPtr h, uint f);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern IntPtr FindWindow(string c, string t);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] static extern bool IsHungAppWindow(IntPtr h);
  [DllImport("user32.dll")] static extern short GetAsyncKeyState(int vk);
  [DllImport("user32.dll")] static extern bool GetCursorPos(out POINT p);
  [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc f, IntPtr l);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] static extern int GetWindowLong(IntPtr h, int i);

  static Dictionary<uint, string> names = new Dictionary<uint, string>();
  static bool wasDown, tejon; static int downTicks, tick;

  static string Name(uint pid) {
    string n;
    if (!names.TryGetValue(pid, out n)) {
      try { using (Process p = Process.GetProcessById((int)pid)) n = p.ProcessName; } catch { n = "?"; }
      names[pid] = n;
    }
    return n;
  }
  static string Cls(IntPtr h) { StringBuilder c = new StringBuilder(128); GetClassName(h, c, 128); return c.ToString(); }
  static string Who(IntPtr h) {
    if (h == IntPtr.Zero) return "-";
    uint pid; GetWindowThreadProcessId(h, out pid);
    return Name(pid) + "(" + pid + ")/" + Cls(h);
  }
  static IntPtr Tray(out RECT r) { IntPtr t = FindWindow("Shell_TrayWnd", null); GetWindowRect(t, out r); return t; }
  static int Flags(uint tid, out IntPtr capture) {
    GTI g = new GTI(); g.cb = Marshal.SizeOf(typeof(GTI)); GetGUIThreadInfo(tid, ref g);
    capture = g.capture; return g.flags & ~1; // sin el bit del cursor parpadeante: cambia solo
  }

  public static string Sample() {
    if (tick++ % 20 == 0) { // una vez por segundo: refresca nombres (pids reutilizados) y si TejonMap corre
      names.Clear();
      Process[] ps = Process.GetProcessesByName("TejonMap"); tejon = ps.Length > 0;
      foreach (Process p in ps) p.Dispose();
    }
    RECT r; IntPtr tray = Tray(out r);
    string over = "";
    for (int i = 1; i <= 3; i++) {
      POINT p; p.X = r.L + (r.R - r.L) * i / 4; p.Y = (r.T + r.B) / 2;
      string w = Who(GetAncestor(WindowFromPoint(p), 2)); // 2 = GA_ROOT
      if (over.IndexOf(w) < 0) over += (over.Length > 0 ? "," : "") + w;
    }
    IntPtr cap, capBar; uint pid;
    int f = Flags(0, out cap);
    int fb = Flags(GetWindowThreadProcessId(tray, out pid), out capBar);
    return "foco=" + Who(GetForegroundWindow())
      + " | captura=" + Who(cap)
      + " | flags=0x" + f.ToString("X")
      + " | flagsBarra=0x" + fb.ToString("X")
      + " | sobreBarra=" + over
      + " | explorerColgado=" + IsHungAppWindow(tray)
      + " | botonRetenido=" + (downTicks > 40)
      + " | tejonmap=" + tejon;
  }

  // Devuelve null si no hubo un clic izquierdo nuevo desde la llamada anterior.
  public static string Click() {
    short st = GetAsyncKeyState(1); bool down = (st & 0x8000) != 0;
    bool click = (st & 1) != 0 || (down && !wasDown); // bit bajo = pulsado entre dos sondeos
    wasDown = down; downTicks = down ? downTicks + 1 : 0;
    if (!click) return null;
    POINT p; GetCursorPos(out p); RECT r; Tray(out r);
    IntPtr root = GetAncestor(WindowFromPoint(p), 2); string c = Cls(root);
    // shortcut: en monitores secundarios solo se detecta la barra si el clic le llega a ella; ampliar si hace falta
    bool bar = (p.X >= r.L && p.X < r.R && p.Y >= r.T && p.Y < r.B) || c == "Shell_TrayWnd" || c == "Shell_SecondaryTrayWnd";
    return "x=" + p.X + " y=" + p.Y + " | enBarra=" + bar + " | bajo=" + Who(root);
  }

  public static string Snapshot() {
    RECT tb; Tray(out tb); StringBuilder o = new StringBuilder();
    EnumWindows(delegate(IntPtr h, IntPtr l) {
      if (!IsWindowVisible(h)) return true;
      int ex = GetWindowLong(h, -20); RECT r; GetWindowRect(h, out r); // -20 = GWL_EXSTYLE
      if (IsHungAppWindow(h)) o.AppendLine("  COLGADA: " + Who(h));
      if (r.L < tb.R && r.R > tb.L && r.T < tb.B && r.B > tb.T)
        o.AppendLine("  cubreBarra: " + Who(h) + " rect=" + r.L + "," + r.T + "," + r.R + "," + r.B
          + " topmost=" + ((ex & 0x8) != 0) + " layered=" + ((ex & 0x80000) != 0) + " clicLaAtraviesa=" + ((ex & 0x20) != 0));
      return true;
    }, IntPtr.Zero);
    return o.ToString();
  }
}
'@

$log = Join-Path ([Environment]::GetFolderPath('Desktop')) 'tejonmap-taskbar-watch.log'

function Write-Log($text) {
  $line = "{0:yyyy-MM-dd HH:mm:ss.fff} | {1}" -f (Get-Date), $text
  Add-Content -Path $log -Value $line -Encoding UTF8
  $line
}

function Write-Snapshot($why) {
  Write-Log "=== FOTO: $why ==="
  Write-Log ("  estado: " + [TbWatch]::Sample())
  $before = @{}; Get-Process | ForEach-Object { $before[$_.Id] = $_.CPU }
  Start-Sleep -Milliseconds 500
  $top = Get-Process | Where-Object { $_.CPU -and $before.ContainsKey($_.Id) } |
    ForEach-Object { [pscustomobject]@{ N = "$($_.Name)($($_.Id))"; D = $_.CPU - $before[$_.Id] } } |
    Sort-Object D -Descending | Select-Object -First 5
  # D son segundos de CPU en 0.5 s; x200 = % de un nucleo
  Write-Log ("  cpu: " + (($top | ForEach-Object { "{0}={1:N0}%" -f $_.N, ($_.D * 200) }) -join ', '))
  [TbWatch]::Snapshot().TrimEnd() -split "`r?`n" | ForEach-Object { Write-Log $_ }
}

"Registrando en $log"
"Ctrl+C para terminar. Cualquier tecla en esta ventana fuerza una FOTO."
$prev = ''; $barClicks = 0; $lastSnap = [datetime]::MinValue
while ($true) {
  $c = [TbWatch]::Click()
  $s = [TbWatch]::Sample()
  if ($s -ne $prev) { Write-Log $s; $prev = $s; $barClicks = 0 }
  if ($c) {
    Write-Log "CLIC | $c"
    if ($c -match 'enBarra=True') {
      $barClicks++
      $why = if ($c -notmatch 'bajo=explorer\(') { 'CLIC EN ZONA DE LA BARRA RECIBIDO POR OTRA VENTANA' }
             elseif ($barClicks -ge 3) { 'POSIBLE BLOQUEO: 3 clics seguidos en la barra sin ningun cambio' }
      if ($why -and ((Get-Date) - $lastSnap).TotalSeconds -gt 30) {
        Write-Snapshot $why; $lastSnap = Get-Date; $barClicks = 0
      }
    }
  }
  if (-not [Console]::IsInputRedirected -and [Console]::KeyAvailable) {
    $null = [Console]::ReadKey($true)
    Write-Snapshot 'MARCA'
  }
  Start-Sleep -Milliseconds 50
}
