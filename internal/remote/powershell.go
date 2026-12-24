// The way scripts reach PowerShell and start programs there follows herdr (src/remote/attach.rs,
// Apache-2.0), see THIRD_PARTY_NOTICES.md.

package remote

import (
	"encoding/base64"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// The scripts are for Windows PowerShell 5.1. They use .NET instead of commands from modules: those load
// slowly, and not at all with the PSModulePath of a newer PowerShell. Input and output are raw streams, so
// that PowerShell changes no byte. No script may name the variable for its input, which makes PowerShell
// read stdin itself.
const (
	// maxLine is how long a command line for cmd.exe can be.
	maxLine = 8191

	prelude = `$ErrorActionPreference='Stop';$ProgressPreference='SilentlyContinue';$PSModuleAutoLoadingPreference='None'
$out=[Console]::OpenStandardOutput()
function Say($s){$b=[Text.Encoding]::UTF8.GetBytes($s);$out.Write($b,0,$b.Length);$out.Flush()}
function Quit($c,$s){if($c){$b=[Text.Encoding]::UTF8.GetBytes("$s` + "`n" + statusMarker + "$c`n" + `");[Console]::OpenStandardError().Write($b,0,$b.Length)};exit $c}
function Info($p,$a){$i=[Diagnostics.ProcessStartInfo]::new($p,$a);$i.UseShellExecute=$false;$i}
function Run($p,$a){$q=[Diagnostics.Process]::Start((Info $p $a));$q.WaitForExit();$q.ExitCode}
`
	sayReady = "Say \"`n" + readyMarker + "`n\"\n"

	// findQcrew sets $p to the qcrew in PATH or where the installer puts it, '' without one, and $def to
	// the latter place.
	findQcrew = `$def=$env:LOCALAPPDATA;if(!$def){$def=[Environment]::GetFolderPath('LocalApplicationData')}
$def+='\Programs\qcrew\bin\qcrew.exe';$p=''
foreach($d in "$env:PATH".Split(';')){try{$f=[IO.Path]::Combine($d.Trim(' "'),'qcrew.exe');if([IO.Path]::IsPathRooted($f) -and [IO.File]::Exists($f)){$p=$f;break}}catch{}}
if(!$p -and [IO.File]::Exists($def)){$p=$def}
`
)

// powershell is the command line that runs script on Windows. Encoded, it means the same to cmd.exe and to
// PowerShell. An error of the script ends it with status 1.
func powershell(script string) string {
	units := utf16.Encode([]rune(prelude + "try{\n" + script + "\n}catch{Quit 1 ($_.Exception.GetBaseException().Message)}"))
	b := make([]byte, 0, 2*len(units))
	for _, u := range units {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return "powershell.exe -NoLogo -NoProfile -NonInteractive -OutputFormat Text -EncodedCommand " +
		base64.StdEncoding.EncodeToString(b)
}

// literal is s as a string of PowerShell, which also takes typographic quotes as the end of one.
func literal(s string) string {
	return "'" + strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛").Replace(s) + "'"
}

// startQcrew is a script that runs qcrew with the streams of ssh. args must be plain words.
func startQcrew(args string) string {
	return findQcrew + `if(!$p){Quit 127 'qcrew was not found'}
Quit (Run $p '` + args + `')`
}
