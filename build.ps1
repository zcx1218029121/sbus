param($a, $b)
Write-Output "开始编译"
if ($a -like "windows"){
    Rename-Item -Path "modd-windows.conf" -NewName "modd.conf"
 }
 if ($a -like "linux"){
      Rename-Item -Path "modd-linux.conf" -NewName "modd.conf"
  }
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