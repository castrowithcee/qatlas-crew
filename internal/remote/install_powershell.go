package remote

import (
	"regexp"
	"strings"
)

// maxWindowsPath keeps the scripts that name a path below maxLine.
const maxWindowsPath = 400

// windowsAbs says whether path is absolute on Windows, with a drive or on a share.
var windowsAbs = regexp.MustCompile(`^([A-Za-z]:\\|\\\\[^\\])`).MatchString

// detectWindows is detectScript for PowerShell. The program is one of qcrew if it lies below the folders
// of the user as the installer leaves it.
const detectWindows = sumWindows + findQcrew + `$a=$env:PROCESSOR_ARCHITEW6432;if(!$a){$a=$env:PROCESSOR_ARCHITECTURE}
$t='none'
if($p){$t='foreign'
if($p.EndsWith('\bin\qcrew.exe','OrdinalIgnoreCase')){$l=$p.Substring(0,$p.Length-14)+'\share\doc\qcrew\LICENSE'
foreach($h in $env:USERPROFILE,$env:LOCALAPPDATA){if($h -and $p.StartsWith($h.TrimEnd('\')+'\','OrdinalIgnoreCase') -and [IO.File]::Exists($l) -and !(IsLink $p) -and !(IsLink $l)){$t='managed'}}}
try{$i=Info $p 'version';$i.RedirectStandardOutput=$true;$q=[Diagnostics.Process]::Start($i);Say "version=$($q.StandardOutput.ReadToEnd().Split("` + "`r`n" + `")[0])` + "`n" + `"}catch{}
try{Say "sha256=$(Sum $p)` + "`n" + `"}catch{}
}else{$p=$def}
Say "os=Windows` + "`narch=$a`nsum=ok`nstate=$t`npath=$p`n" + `"
`

const sumWindows = `function IsLink($f){([int][IO.File]::GetAttributes($f) -band 1024) -ne 0}
function Sum($f){$r=[IO.File]::OpenRead($f);try{$b=[Security.Cryptography.SHA256CryptoServiceProvider]::new().ComputeHash($r)}finally{$r.Dispose()};[BitConverter]::ToString($b).Replace('-','').ToLowerInvariant()}
`

// receiveWindows is receive for PowerShell. Drop removes a file if it can.
const receiveWindows = sumWindows + `function Drop($f){try{[IO.File]::Delete($f)}catch{}}
function Receive($f,$want){[void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($f))
$w=[IO.File]::Open($f,'CreateNew');try{[Console]::OpenStandardInput().CopyTo($w)}finally{$w.Dispose()}
if((Sum $f) -ne $want){throw 'the checksum does not match, the transfer was incomplete or damaged'}}
`

// replaceWindows puts the program at $n in the place of the one at $d. That one may run, so it is moved
// aside as by an update, which also removes it later. Another process, such as a virus scanner, may hold
// either file for a moment.
const replaceWindows = `function Shift($a,$b){for($i=0;;$i++){try{[IO.File]::Move($a,$b);return}catch{if($i -ge 15){throw}};[Threading.Thread]::Sleep(200)}}
$old="$d.old";try{[IO.File]::Delete($old)}catch{$old+='-'+[Guid]::NewGuid().ToString('N')}
$had=[IO.File]::Exists($d);if($had){Shift $d $old}
try{Shift $n $d}catch{$e=$_;if($had){try{Shift $old $d}catch{throw "cannot replace the program, the previous one is now at $old"}};throw $e}
Drop $old
`

// windowsInstall makes the scripts for Windows.
type windowsInstall installation

// paths sets $d to the program, $x to the prefix and $new to what follows a name until it is in place.
func (i windowsInstall) paths() string {
	return "$d=" + literal(i.dest) + ";$x=[IO.Path]::GetDirectoryName([IO.Path]::GetDirectoryName($d));$new='.new-" + i.token + "'\n"
}

func (i windowsInstall) receive(name, sum string) string {
	return powershell(sayReady + receiveWindows + i.paths() + `$n="$x\"+` + windowsName(name) + `+$new
try{Receive $n '` + sum + `'}catch{$e=$_;Drop $n;throw $e}`)
}

func (i windowsInstall) commit(sum string) string {
	others := `$l="$x\"+` + windowsName(licenseFile) + `;if(![IO.File]::Exists($l)){[void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($l));[IO.File]::WriteAllText($l,` + literal(ownLicense) + `)}`
	if len(i.files) > 0 {
		others = "foreach($f in " + i.names() + `){[IO.File]::Copy("$x\$f$new","$x\$f",$true);Drop "$x\$f$new"}`
	}
	unchanged := ""
	if i.replaces != "" {
		unchanged = "if((Sum $d) -ne " + literal(i.replaces) + "){throw " + literal(changedThere) + "}\n"
	}
	return powershell(sayReady + receiveWindows + i.paths() + `$n="$d$new"
try{Receive $n '` + sum + `'
$r=1;try{$r=Run $n 'version'}catch{};if($r -ne 0){throw 'the new program does not run there'}
if([IO.Directory]::Exists($d) -or ([IO.File]::Exists($d) -and (IsLink $d))){throw 'the program there is no regular file'}
` + unchanged + others + "\n" + replaceWindows + `}catch{$e=$_;Drop $n;throw $e}`)
}

func (i windowsInstall) discard() string {
	return powershell(sayReady + receiveWindows + i.paths() + "foreach($f in " + i.names() + `){Drop "$x\$f$new"}`)
}

func (i windowsInstall) names() string {
	names := make([]string, len(i.files))
	for n, name := range i.files {
		names[n] = windowsName(name)
	}
	return strings.Join(names, ",")
}

// windowsName is the literal of a path below the prefix.
func windowsName(name string) string { return literal(strings.ReplaceAll(name, "/", `\`)) }
