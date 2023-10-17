param($a, $b)
$env:GOOS ="$a"
$env:GOARCH ="$b"

bali --cleanup
bali -z 