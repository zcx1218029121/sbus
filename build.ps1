param($a, $b)
$env:GOOS ="$a"
$env:GOARCH ="$b"
$out_path = "./out/agent"
$data= Get-Date -Format "yyyy_MM_dd_HH_mm_ss"
Write-Output "---- Clear output ------"
$Host.UI.RawUI.For
Remove-Item -r ./build
Write-Output "---- Start compiling  GOOS=$a GOARCH=$b ----"
# copy config



Write-Output "---- build go stuff ----"
if ($a -like "windows"){
    # windows 环境下添加 .exe
    go build -ldflags="-s -w" -o $out_path/main.exe  ./cmd/main.go
}else{
    go build -ldflags="-s -w" -o $out_path/main  ./cmd/main.go
}
# upx 套壳压缩二进制文件 需要正確配置upx
Write-Output "---- upx Compress ----"
if ($a -like "windows"){
    # windows 环境下添加 .exe
    upx --best $out_path/main.exe
}else{
    upx --best $out_path/main
}
Compress-Archive -Path ./out/* -DestinationPath ./out/release_A40i_$data.zip

# check
if ($LastExitCode -ne 0) {
    Write-Output "--- faild ---"
    exit 1
}else {
    Write-Output "---  Ok ---"
}
