<?php

declare(strict_types=1);

use Spiral\Goridge;
use Spiral\RoadRunner;

ini_set('display_errors', 'stderr');
require __DIR__ . '/vendor/autoload.php';

$relayAddr = getenv('RR_RELAY');
$relay = ($relayAddr === false || $relayAddr === '' || $relayAddr === 'pipes')
    ? new Goridge\StreamRelay(STDIN, STDOUT)
    : Goridge\Relay::create($relayAddr);

$rr = new RoadRunner\Worker($relay);

while ($in = $rr->waitPayload()) {
    try {
        fwrite(STDERR, json_encode(['message' => (string) $in->body, 'status' => 'ERROR'], JSON_THROW_ON_ERROR) . "\n");
        $rr->respond(new RoadRunner\Payload('ok'));
    } catch (\Throwable $e) {
        $rr->error((string) $e);
    }
}
