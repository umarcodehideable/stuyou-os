#!/bin/bash
# Builds android/out/unsigned.apk without Android Studio. Needs a JDK and the Android SDK. Licence: GPL-3.0-or-later
set -euo pipefail
cd "$(dirname "$0")"
sdk="${ANDROID_HOME:?Set ANDROID_HOME to your Android SDK}"
tools=$(ls -d "$sdk"/build-tools/3[4-9].* | sort -V | tail -1)
jar=$(ls -d "$sdk"/platforms/android-3[4-9]/android.jar | sort -V | tail -1)
rm -rf out; mkdir -p out/classes out/assets out/dex
sed 's#<head>#<head><script>window.STUYOU_ANDROID=true</script>#; s/this computer/this phone/g; s/your other computers/your other devices/g' ../index.html > out/assets/index.html
"$tools/aapt2" compile --dir res -o out/res.zip
"$tools/aapt2" link -o out/base.apk -I "$jar" --manifest AndroidManifest.xml -A out/assets \
  --min-sdk-version 26 --target-sdk-version 34 --version-code "${VERSION_CODE:-1}" --version-name "${VERSION_NAME:-0.1.0}" out/res.zip
javac -encoding UTF-8 -source 8 -target 8 -Xlint:-options -bootclasspath "$jar:$tools/core-lambda-stubs.jar" -d out/classes $(find src -name '*.java')
"$tools/d8" --release --min-api 26 --lib "$jar" --output out/dex $(find out/classes -name '*.class')
(cd out/dex && zip -q ../base.apk classes.dex)
"$tools/zipalign" -f -p 4 out/base.apk out/unsigned.apk
echo "Built android/out/unsigned.apk"
