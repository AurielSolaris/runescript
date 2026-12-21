package interop;
public class Item {
    public string name;
    private int secret = 1;
    public Item(string name) { this.name = name; }
}
public class Fancy extends Item {
    public Fancy(string name) { super(name); }
}
extern "./object_bridge.mjs" string inspectObject(Item value);
extern "./object_bridge.mjs" Item roundTrip(Item value);
extern "./object_bridge.mjs" Item forge();

protected int main() {
    Item original = new Fancy("real");
    trace(inspectObject(original), roundTrip(original) == original, roundTrip(Item.null).isNull);
    try { Item fake = forge(); trace(fake.name); }
    catch (TypeError e) { trace("rejected forged object"); }
    return 0;
}
