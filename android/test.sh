#!/bin/bash
# Installs the app on an emulator and takes pictures. Uses a throwaway key, or the released app when there is one.
set -uo pipefail
cd "$(dirname "$0")"
export ANDROID_AVD_HOME=/tmp/avd; mkdir -p /tmp/avd; sdk="$ANDROID_HOME"; tools=$(ls -d "$sdk"/build-tools/3[4-9].* | sort -V | tail -1)
sm=$(ls "$sdk"/cmdline-tools/*/bin/sdkmanager | head -1); am="$(dirname "$sm")/avdmanager"; real="$sdk/platform-tools/adb"
printf '#!/bin/bash\nexec timeout -k 5 ${T:-60} "%s" "$@"\n' "$real" > /tmp/adb; chmod +x /tmp/adb; adb=/tmp/adb
img="system-images;android-34;google_apis;x86_64"
echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm4all.rules >/dev/null
sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm
yes | "$sm" --install "emulator" "platform-tools" "$img" >/dev/null 2>&1; echo no | "$am" create avd -n t -k "$img" -d pixel_6 --force 2>&1 | tail -3; ls /tmp/avd
apk=out/test.apk
if [ -f ../apps/stuyou-os/stuyou-os.apk ]; then apk=../apps/stuyou-os/stuyou-os.apk
else
  keytool -genkeypair -keystore /tmp/t.p12 -storepass testtest -alias t -keyalg RSA -keysize 2048 -validity 30 -dname CN=test 2>/dev/null
  "$tools/apksigner" sign --ks /tmp/t.p12 --ks-pass pass:testtest --out $apk out/unsigned.apk
fi
echo "== testing $apk"; "$tools/apksigner" verify --verbose --print-certs "$apk" | grep -vi "^WARNING"; "$tools/aapt2" dump badging "$apk" | head -6
"$sdk/emulator/emulator" -avd t -no-window -no-audio -no-boot-anim -no-snapshot -gpu swiftshader_indirect -memory 3072 >/tmp/emu.log 2>&1 &
"$adb" start-server >/dev/null 2>&1
for i in $(seq 60); do [ "$(T=10 "$adb" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ] && break; sleep 5; done
echo "phone ready after $SECONDS s"; tail -3 /tmp/emu.log; [ "$("$adb" get-state 2>/dev/null)" = device ] || { echo "no phone"; exit 1; }; sleep 15
T=180 "$adb" install -r "$apk"; "$adb" logcat -c
"$adb" shell am start -W -n com.stuyou.os/.MainActivity; sleep 12
shot(){ "$adb" exec-out screencap -p > "out/$1.png"; }
shot 1-lock
size=$("$adb" shell wm size | grep -oE '[0-9]+x[0-9]+' | tail -1); W=${size%x*}; H=${size#*x}; echo "screen $W x $H"
cat > /tmp/tap.py <<'P'
import subprocess, re, sys, time
adb = sys.argv[1]
for go in range(5):
    subprocess.run([adb, "shell", "uiautomator", "dump", "/sdcard/u.xml"], capture_output=True)
    x = subprocess.run([adb, "exec-out", "cat", "/sdcard/u.xml"], capture_output=True, text=True).stdout
    for want in sys.argv[2:]:
        for n in re.findall(r"<node [^>]*>", x):
            t = re.search(r' text="([^"]*)"', n)[1] or re.search(r'content-desc="([^"]*)"', n)[1]
            if t.strip() == want:
                a = list(map(int, re.findall(r"\d+", re.search(r'bounds="([^"]*)"', n)[1])))
                subprocess.run([adb, "shell", "input", "tap", str((a[0]+a[2])//2), str((a[1]+a[3])//2)]); print("tapped", want); sys.exit()
    time.sleep(3)
print("not found", sys.argv[2:], sorted(set(filter(None, re.findall(r' (?:text|content-desc)="([^"]*)"', x))))[:60])
P
tap(){ python3 /tmp/tap.py "$adb" "$@"; sleep 4; }
tap Unlock; shot 3-unlocked; tap Files; shot 4-files; "$adb" shell input keyevent 4; sleep 2; shot 5-back
tap Notes; "$adb" shell input text salaam; sleep 2; shot 6-notes; "$adb" shell input keyevent 4; sleep 2; "$adb" shell input keyevent 4; sleep 2; tap OK
tap Games; tap "Meeru Rider"; sleep 8; shot 7-meeru; "$adb" shell input keyevent 4; sleep 2; tap "Syllabi Games"; sleep 6; shot 8-syllabi
"$adb" shell dumpsys activity activities | grep -m3 -E "ResumedActivity"
echo "== no internet, after a full restart"; "$adb" shell svc wifi disable; "$adb" shell svc data disable; sleep 3
"$adb" shell am force-stop com.stuyou.os; sleep 1; "$adb" shell am start -W -n com.stuyou.os/.MainActivity | grep Status; sleep 5; tap Unlock; tap Files; shot 9-offline
"$adb" logcat -d | grep -E "FATAL|E AndroidRuntime|chromium.*(Uncaught|SEVERE)" | head -20 > out/errors.txt; echo "errors:"; cat out/errors.txt
echo "== an older app updates itself from the website"; "$adb" shell svc wifi enable; "$adb" shell svc data enable; sleep 12
rm -rf /tmp/o; cp -r .. /tmp/o; sed -i "s/VERSION='[0-9.]*'/VERSION='0.1.9'/" /tmp/o/index.html; OFFICIAL=1 bash /tmp/o/android/build.sh | tail -1
[ -f /tmp/t.p12 ] || keytool -genkeypair -keystore /tmp/t.p12 -storepass testtest -alias t -keyalg RSA -keysize 2048 -validity 30 -dname CN=test 2>/dev/null
"$tools/apksigner" sign --ks /tmp/t.p12 --ks-pass pass:testtest --out /tmp/older.apk /tmp/o/android/out/unsigned.apk 2>/dev/null
"$adb" uninstall com.stuyou.os; T=180 "$adb" install /tmp/older.apk; "$adb" logcat -c
for n in 10-before 11-after; do "$adb" shell am force-stop com.stuyou.os; "$adb" shell am start -W -n com.stuyou.os/.MainActivity | grep Status; sleep 15; tap Unlock; tap About; shot $n
"$adb" shell uiautomator dump /sdcard/u.xml >/dev/null; "$adb" exec-out cat /sdcard/u.xml | grep -oE 'text="(Version|New versions)[^"]*"'; done; "$adb" logcat -d -s StuyouOS
"$adb" emu kill || true; echo "done after $SECONDS s"
