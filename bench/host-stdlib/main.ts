import { createCipheriv, createDecipheriv, createHash, createHmac, randomBytes, timingSafeEqual } from "node:crypto";
import { Agent, request } from "node:http";

const key = Buffer.from("0123456789abcdef0123456789abcdef");
const aad = Buffer.from("benchmark");

function score(data: Buffer): number {
    return data.length + data[0];
}

function seal(data: Buffer): Buffer {
    const nonce = randomBytes(12);
    const cipher = createCipheriv("aes-256-gcm", key, nonce);
    cipher.setAAD(aad);
    return Buffer.concat([nonce, cipher.update(data), cipher.final(), cipher.getAuthTag()]);
}

function open(sealed: Buffer): Buffer {
    const decipher = createDecipheriv("aes-256-gcm", key, sealed.subarray(0, 12));
    decipher.setAAD(aad);
    decipher.setAuthTag(sealed.subarray(-16));
    return Buffer.concat([decipher.update(sealed.subarray(12, -16)), decipher.final()]);
}

function cryptoWorkload(name: string, size: number): () => number {
    const data = Buffer.alloc(size, 97);
    const mac = () => createHmac("sha256", key).update(data).digest();
    switch (name) {
        case "random": return () => randomBytes(size).length;
        case "sha256": return () => score(createHash("sha256").update(data).digest());
        case "sha512": return () => score(createHash("sha512").update(data).digest());
        case "hmac": return () => score(mac());
        case "hmac-verify": {
            const tag = mac();
            return () => Number(timingSafeEqual(tag, mac()));
        }
        case "aes-seal": return () => seal(data).length;
        case "aes-open": {
            const sealed = seal(data);
            return () => score(open(sealed));
        }
        default: throw new Error(name);
    }
}

function httpWorkload(name: string, size: number, url: string): () => Promise<number> {
    const target = new URL(url);
    const agent = new Agent({ keepAlive: true, maxSockets: 1 });
    const data = name === "http-post-bytes" ? Buffer.alloc(size, 97) : undefined;
    const options = data
        ? { agent, method: "POST", headers: { "Content-Type": "application/octet-stream", "Content-Length": data.length } }
        : { agent, method: "GET" };
    return () => new Promise((resolve, reject) => {
        const req = request(target, options, (response) => {
            const chunks: Buffer[] = [];
            response.on("data", (chunk: Buffer) => chunks.push(chunk));
            response.on("end", () => {
                const body = Buffer.concat(chunks);
                resolve(response.statusCode! + (name === "http-get-text" ? body.toString("utf8").length : score(body)));
            });
            response.on("error", reject);
        });
        req.on("error", reject);
        req.end(data);
    });
}

const [name, sizeArg, repeatsArg, warmupsArg, samplesArg, url] = process.argv.slice(2);
const [size, repeats, warmups, samples] = [sizeArg, repeatsArg, warmupsArg, samplesArg].map(Number);
const isHTTP = name.startsWith("http-");
const fetch = isHTTP ? httpWorkload(name, size, url) : undefined;
const crypto = isHTTP ? undefined : cryptoWorkload(name, size);
for (let sample = 0; sample < warmups + samples; sample++) {
    let checksum = 0;
    const start = process.hrtime.bigint();
    if (fetch) {
        for (let i = 0; i < repeats; i++) checksum += await fetch();
    } else {
        for (let i = 0; i < repeats; i++) checksum += crypto!();
    }
    const elapsed = process.hrtime.bigint() - start;
    if (sample >= warmups) console.log(String(elapsed), checksum);
}
