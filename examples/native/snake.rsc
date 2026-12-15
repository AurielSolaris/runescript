package game;

use "rune.gfx";
use "rune.gui";
use "std:time";

// Cells run left to right across a 20 by 16 board, tail first.
protected bool occupied(Array<int> body, int cell, int start) {
    for (int i = start; i < body.length; i++) {
        if (body[i] == cell) { return true; }
    }
    return false;
}

protected int placeFood(Array<int> body, int seed) {
    // Step by a number coprime to 320 so every cell is visited.
    int cell = seed % 320;
    while (occupied(body, cell, 0)) {
        cell = (cell + 73) % 320;
    }
    return cell;
}

protected int advance(int head, int direction) {
    if (direction == 1 && head % 20 == 19) { return head - 19; }
    if (direction == -1 && head % 20 == 0) { return head + 19; }
    return (head + direction + 320) % 320;
}

protected int main() {
    gfx.openWindow(528, 520, "Snake");
    gfx.setFPS(60);
    gfx.Color ink = gfx.rgba(17, 24, 38, 255);
    gfx.Color board = gfx.rgba(27, 40, 55, 255);
    gfx.Color tile = gfx.rgba(31, 46, 62, 255);
    gfx.Color mint = gfx.rgba(65, 211, 158, 255);
    gfx.Color lime = gfx.rgba(195, 247, 107, 255);
    gfx.Color coral = gfx.rgba(255, 104, 94, 255);
    gfx.Color white = gfx.rgba(236, 244, 252, 255);
    gfx.Color muted = gfx.rgba(164, 185, 207, 255);

    Array<int> body = [164, 165, 166, 167];
    int food = 174;
    int direction = 1;
    int turn = 1;
    int best = 0;
    int seed = 0;
    float64 elapsed = 0.0;
    float64 previous = time.now();
    float64 sample = previous;
    int frames = 0;
    int fps = 0;
    bool uncapped = false;
    bool fHeld = false;
    bool running = false;
    bool ready = true;
    bool finished = false;
    bool held = false;
    while (!gfx.shouldClose()) {
        float64 now = time.now();
        float64 dt = now - previous;
        previous = now;
        if (now - sample >= 0.5) {
            fps = (int) ((float64) frames / (now - sample) + 0.5);
            frames = 0;
            sample = now;
        }
        bool f = gfx.keyDown("F");
        if (f && !fHeld) {
            uncapped = !uncapped;
            if (uncapped) { gfx.setFPS(0); }
            else { gfx.setFPS(60); }
            sample = now;
            frames = 0;
        }
        fHeld = f;
        seed = (seed + 37) % 320;
        bool space = gfx.keyDown("Space");
        bool toggle = space && !held;
        held = space;
        if (running) {
            // Queue one perpendicular turn per step to prevent instant reversal.
            if (turn == direction) {
                if (direction == 1 || direction == -1) {
                    if (gfx.keyDown("Up") || gfx.keyDown("W")) { turn = -20; }
                    else if (gfx.keyDown("Down") || gfx.keyDown("S")) { turn = 20; }
                } else {
                    if (gfx.keyDown("Left") || gfx.keyDown("A")) { turn = -1; }
                    else if (gfx.keyDown("Right") || gfx.keyDown("D")) { turn = 1; }
                }
            }
            // Ignore long stalls when returning to a backgrounded tab.
            if (dt < 0.5) { elapsed += dt; }
            while (running && elapsed >= 0.15) {
                elapsed -= 0.15;
                direction = turn;
                int head = body[body.length - 1];
                int next = advance(head, direction);
                // The tail vacates its cell on a normal step.
                if (occupied(body, next, 1)) {
                    finished = true;
                } else if (next == food) {
                    body.push(next);
                    if (body.length == 320) {
                        finished = true;
                        food = -1;
                    } else {
                        food = placeFood(body, seed);
                    }
                } else {
                    for (int i = 1; i < body.length; i++) {
                        body[i - 1] = body[i];
                    }
                    body[body.length - 1] = next;
                }
                if (finished) { running = false; }
            }
        }

        int score = body.length - 4;
        if (score > best) { best = score; }
        gfx.beginFrame();
        gfx.clear(ink);
        gfx.text("SNAKE", 24, 20, 32, lime);
        gfx.text($"SCORE  {score}", 228, 28, 18, white);
        gfx.text($"BEST  {best}", 388, 28, 18, muted);
        gfx.rectangle(24, 72, 480, 384, board);
        for (int row = 0; row < 16; row++) {
            for (int col = row % 2; col < 20; col += 2) {
                gfx.rectangle(24 + col * 24, 72 + row * 24, 24, 24, tile);
            }
        }
        if (food >= 0) {
            int fx = 36 + (food % 20) * 24;
            int fy = 84 + (food / 20) * 24;
            gfx.circle(gfx.vector((float32) fx, (float32) fy), 8.0, coral);
            gfx.rectangle(fx + 1, fy - 10, 5, 3, lime);
        }
        for (int i = 0; i < body.length; i++) {
            int x = 24 + (body[i] % 20) * 24;
            int y = 72 + (body[i] / 20) * 24;
            if (i == body.length - 1) {
                gfx.rectangle(x + 1, y + 1, 22, 22, lime);
                if (direction == 1 || direction == -1) {
                    gfx.rectangle(x + 10 + direction * 5, y + 5, 4, 4, ink);
                    gfx.rectangle(x + 10 + direction * 5, y + 15, 4, 4, ink);
                } else {
                    gfx.rectangle(x + 5, y + 10 + direction / 4, 4, 4, ink);
                    gfx.rectangle(x + 15, y + 10 + direction / 4, 4, 4, ink);
                }
            } else {
                gfx.rectangle(x + 2, y + 2, 20, 20, mint);
            }
        }

        string action = "Pause";
        if (!running) {
            action = "Resume";
            string message = "Paused";
            if (finished) {
                message = "Game over";
                if (food == -1) { message = "You win!"; }
                action = "Play again";
            } else if (ready) {
                action = "Start";
                message = "Ready?";
            }
            gfx.text(message, 42, 94, 24, white);
        }
        gfx.text("Arrows / WASD to turn", 24, 473, 16, white);
        gfx.text($"Space to {action}", 24, 493, 14, muted);
        gfx.text($"{fps} FPS", 242, 473, 16, lime);
        string limit = "F: 60 cap";
        if (uncapped) { limit = "F: Uncapped"; }
        gfx.text(limit, 242, 493, 14, muted);
        if (gui.button(368, 470, 136, 36, action) || toggle) {
            if (finished) {
                body = [164, 165, 166, 167];
                food = 174;
                direction = 1;
                turn = 1;
                finished = false;
            }
            elapsed = 0.0;
            running = !running;
            ready = false;
        }
        gfx.endFrame();
        frames++;
    }
    gfx.closeWindow();
    return 0;
}
