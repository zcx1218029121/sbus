
$env:GOOS ="$a"
$env:GOARCH ="$b"
bali --cleanup

bali -z
if ($a -like "windows"){
    Rename-Item -Path "modd.conf" -NewName "modd-windows.conf"
}
if ($a -like "linux"){
     Rename-Item -Path "modd.conf" -NewName "modd-linux.conf" 
}