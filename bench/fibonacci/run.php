<?php
function fibonacci(int $n): int {
    if ($n < 2) return $n;
    return fibonacci($n - 1) + fibonacci($n - 2);
}

function benchmark(int $budget, int $n): array {
    $total = 0;
    $samples = [];
    while ($total < $budget) {
        $start = hrtime(true);
        $result = fibonacci($n);
        $ms = (hrtime(true) - $start) / 1e6;
        $total += $ms;
        $samples[] = $ms;
    }
    if (!$samples) return [0, 0, 0, 0, 0, 0];
    $mean = $total / count($samples);
    $squares = 0;
    foreach ($samples as $ms) $squares += ($ms - $mean) ** 2;
    return [$mean, sqrt($squares / count($samples)), min($samples), max($samples), count($samples), $result];
}

benchmark((int)$argv[2], (int)$argv[3]);
echo implode(",", benchmark((int)$argv[1], (int)$argv[3])), PHP_EOL;
