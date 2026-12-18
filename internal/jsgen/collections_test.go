package jsgen

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCollectionMutations(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	cmd := exec.Command(node, "--input-type=module")
	cmd.Stdin = strings.NewReader(Runtime() + `
 import assert from "node:assert/strict";
 const a=$rt.signalArray(),m=$rt.signalMap(),s=$rt.signalSet();
 a.push(1);a.push(2);a.push(3);
 const snapshot=a.values();
 a.move(0,2);
 a.removeAt(1);
 a.set(0,9);
 assert.deepEqual(a.values(),[9,1]);
 assert.deepEqual(snapshot,[1,2,3]);
 assert.equal(a.get(1),1);
 assert.equal(a.size(),2);
 assert.throws(()=>a.move(0,5));
 assert.throws(()=>a.get(-1));
 assert.deepEqual(a.values(),[9,1]);
 m.set("__proto__",0);m.set("x",3);
 assert.equal(m.get("__proto__",1),0);
 assert.equal(m.get("absent",2),2);
 assert.deepEqual(m.keys(),["__proto__","x"]);
 m.remove("x");assert.deepEqual(m.values(),[0]);
 s.add("a");s.add("a");s.add("b");s.remove("b");
 assert(s.has("a"));assert.deepEqual(s.values(),["a"]);
 for(const collection of [a,m,s]){collection.clear();assert.equal(collection.size(),0)}
 `)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
}
