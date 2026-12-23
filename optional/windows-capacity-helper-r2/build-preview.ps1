[CmdletBinding()]
param(
  [Parameter(Mandatory=$true)][string]$CompilerPackage,
  [Parameter(Mandatory=$true)][string]$ReferencePackage,
  [Parameter(Mandatory=$true)][string]$OutputDirectory
)
$ErrorActionPreference='Stop'
if (-not [Environment]::Is64BitOperatingSystem) { throw 'Windows x64 required.' }
$utf8=[Text.UTF8Encoding]::new($false)
$source=Join-Path $PSScriptRoot 'HubOptionalRead.cs'
function Assert-Hash([string]$File,[long]$Size,[string]$Sha) {
  $f=Get-Item -LiteralPath $File -Force
  if ($f.PSIsContainer -or ($f.Attributes -band [IO.FileAttributes]::ReparsePoint) -or
      $f.Length -ne $Size -or (Get-FileHash -LiteralPath $File -Algorithm SHA256).Hash.ToLowerInvariant() -cne $Sha) {
    throw 'A pinned build input or output did not match.'
  }
}
Assert-Hash $source 9476 'cf059b6b1b95856372591b6d735e2bcbd8add6f167d7bfb9bf58a74a0095132c'
$CompilerPackage=(Get-Item -LiteralPath $CompilerPackage).FullName
$ReferencePackage=(Get-Item -LiteralPath $ReferencePackage).FullName
Assert-Hash $CompilerPackage 21775071 'fe24ef31a6ffcb7c49383d2fd362763dee291ad9b9d98cc0c19ef80203b99ebc'
Assert-Hash $ReferencePackage 20997929 '8a7e348538e7eb91351696911689f49e3d4f63f8bab517432bbe159b8b1104a2'
$out=[IO.Path]::GetFullPath($OutputDirectory)
if (Test-Path -LiteralPath $out) { throw 'Use a new output directory.' }
if ($out -match '[,=]') { throw 'Output path must not include comma or equals.' }
$base=[IO.DirectoryInfo]::new([IO.Path]::GetDirectoryName($out))
if (!$base.Exists) { throw 'Output parent must already exist.' }
for ($d=$base;$null -ne $d;$d=$d.Parent) {
 if ($d.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Output path must not traverse a junction or symlink.' }
}
[IO.Directory]::CreateDirectory($out)|Out-Null
$work=Join-Path $out '.build-work'
[IO.Directory]::CreateDirectory($work)|Out-Null
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
function Expand-PinnedMembers([string]$Package,[string]$Directory,[bool]$Compiler){
 $zip=[IO.Compression.ZipFile]::OpenRead($Package)
 try {
  $size=[long]0
  foreach($e in $zip.Entries) {
   $n=$e.FullName
   $wanted=if($Compiler){$n.StartsWith('tasks/net472/',[StringComparison]::Ordinal) -and !$n.EndsWith('/')}
      else {$n -in @('build/.NETFramework/v4.8/mscorlib.dll','build/.NETFramework/v4.8/System.dll','build/.NETFramework/v4.8/System.Core.dll','build/.NETFramework/v4.8/System.Security.dll')}
   if(!$wanted){continue}
   if ($n -match '(^/|(^|/)\.\.(/|$)|\\|:)') { throw 'Unexpected package member.' }
   $size+=$e.Length
   if($size -gt 90MB){throw 'SDK extraction size limit.'}
   $p=[IO.Path]::GetFullPath((Join-Path $Directory $n))
   if(!$p.StartsWith($Directory+'\',[StringComparison]::OrdinalIgnoreCase)){throw 'Package traversal.'}
   [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($p)) | Out-Null
   [IO.Compression.ZipFileExtensions]::ExtractToFile($e,$p,$false)
  }
 }finally{$zip.Dispose()}
}
try {
 $compiler=Join-Path $work 'compiler'
 $reference=Join-Path $work 'reference'
 Expand-PinnedMembers $CompilerPackage $compiler $true
 Expand-PinnedMembers $ReferencePackage $reference $false
 $csc=Join-Path $compiler 'tasks/net472/csc.exe'
 $refs=Join-Path $reference 'build/.NETFramework/v4.8'
 Assert-Hash $csc 60184 '48fc3f6dbd905197a6c46b46ce02e230bae2b2862eec59879b62553797999b85'
 $refFiles=@(
   @('mscorlib.dll',2731056,'6b35530467b914b0b195146ca1d1485ddd219afaad6461103f16f54e952f75a9'),
   @('System.dll',1477168,'2fe343569f794f2ca92ee14a41875571a9f21bf92637b8f8ee86306534209cca'),
   @('System.Core.dll',256560,'94a1fc97eb0d36f13acd209bb7207da504c8be10caf7e5096b2c46e671dc6fe2'),
   @('System.Security.dll',73264,'c867ee14fef732c5803c67a5a00797ef62080b29ce71f6fb14e1af325c8d2a3d')
 )
 foreach($f in $refFiles){Assert-Hash (Join-Path $refs $f[0]) $f[1] $f[2]}
 $version=(& $csc /version | Out-String).Trim()
 if($LASTEXITCODE -ne 0 -or $version -cne '4.12.0-3.24572.7 (dfa7fc6b)'){throw 'Unexpected compiler version.'}
 $build=Join-Path $work 'source';[IO.Directory]::CreateDirectory($build)|Out-Null
 $input=Join-Path $build 'HubOptionalRead.cs';Copy-Item -LiteralPath $source -Destination $input
 $exe=Join-Path $build 'HubOptionalRead.exe'
 $args=@('/nologo','/noconfig','/nostdlib+','/deterministic+','/platform:x64','/target:exe','/debug-','/optimize+','/langversion:7.3','/utf8output','/codepage:65001','/define:PRIVATE_NBEAT_CAPACITY',"/pathmap:$build=/_/source")
 foreach($f in $refFiles){$args+=('/reference:'+(Join-Path $refs $f[0]))}
 $args+=("/out:$exe",$input)
 & $csc @args
 if($LASTEXITCODE -ne 0){throw 'Compiler failed.'}
 Assert-Hash $exe 13312 '0fe4eb614eba988d82e55e9d67a92409be7120610e16dc3ed5202f7370bc7772'
 Copy-Item -LiteralPath $exe -Destination (Join-Path $out 'HubOptionalRead.exe')
 Write-Output 'Verified unsigned optional-preview helper: 0fe4eb614eba988d82e55e9d67a92409be7120610e16dc3ed5202f7370bc7772'
}finally{
 # Only remove this invocation's exact new scratch, never an SDK cache or pre-existing path.
 if(Test-Path -LiteralPath $work){
   $dir=Get-Item -LiteralPath $work -Force
   if($dir.FullName -cne (Join-Path $out '.build-work') -or ($dir.Attributes -band [IO.FileAttributes]::ReparsePoint) -or
     @(Get-ChildItem -LiteralPath $work -Recurse -Attributes ReparsePoint -Force).Count){throw 'Work directory needs manual inspection.'}
   Remove-Item -LiteralPath $work -Recurse -Force
 }
}

