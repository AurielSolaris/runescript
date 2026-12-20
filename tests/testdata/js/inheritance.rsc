package inheritance;

// The leaf is deliberately declared before its bases.
public class Boss extends Enemy {
    public Boss(int id) { super(id + 1); }
    public override string kind() { return super.kind() + "/boss"; }
}

public class Entity {
    protected int id;
    public Entity(int id) {
        this.id = id;
        trace("entity", this.id);
        this.beforeReady();
    }
    public void beforeReady() {}
    public string kind() { return "entity"; }
    public string label() { return this.kind(); }
}

public class Actor extends Entity {
    protected int score = 7;
    public Actor(int id) { super(id + 1); this.score += 2; }
    public override void beforeReady() { trace("score uninitialized", this.score.isNull); }
    public override string kind() { return super.kind() + "/actor"; }
    public int points() { return this.score; }
}

public class Enemy extends Actor {
    public Enemy(int id) { super(id + 1); }
    public override string kind() { return super.kind() + "/enemy"; }
}

public class Status {
    public int value;
    public Status() { this.value = 3; return; }
}
public class Ready extends Status {}

public Entity make() { return new Boss(1); }

protected int main() {
    Entity base = make();
    Boss leaf = new Boss(10);
    Array<Entity> all = [base, leaf];
    trace(base.label(), all[1].kind(), all[0] == base, all[1] == leaf);
    trace(leaf.points(), new Ready().value);
    return 0;
}
