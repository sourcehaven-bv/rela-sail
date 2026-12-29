#!/bin/bash
set -eu
root=$1
swiftc -swift-version 6 -D PERSONAL -import-objc-header swift/.build/core/macosx/libsail.h \
  swift/Sources/{DesignPlan,Personal,DocumentTransport,FocusedPrompts,DesignGuide}.swift experiments/designer/guide.swift \
  swift/.build/core/macosx/libsail.a -framework Security -framework CoreFoundation -lresolv -o "$root/guide"
python -c 'import json,sys;sys.path.insert(0,"experiments/designer"); from cases import cases
for s,q,_ in cases: print(json.dumps([s,q]))' | "$root/guide" >"$root/guide.jsonl"
