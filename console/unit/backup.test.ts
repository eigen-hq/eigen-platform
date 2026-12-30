// Unit checks of the backup target helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { checking, emptyForm, kindTitle, plainHttp, requestOf, shown, type TargetForm } from "../src/lib/backup.ts";

const form: TargetForm = {
  ...emptyForm(),
  endpoint: " s3.test ",
  bucket: " bk ",
  accessKey: "AK",
  secretKey: "sk\n",
  prefix: "/a/b/",
  privateNetwork: true,
  // Other kinds' values stay out of the request.
  host: "ignored",
  user: "ignored",
  password: "ignored",
};

test("an address without its https is one all the same, and a region is asked for only when typed", () => {
  assert.deepEqual(requestOf(form), { type: "s3", endpoint: "https://s3.test", region: undefined, bucket: "bk", accessKey: "AK", secretKey: "sk", prefix: "a/b" });
  assert.equal(requestOf({ ...form, region: " eu-1 " }).region, "eu-1");
});

test("a storage box is a server like any other; a key replaces the password", () => {
  const box = { ...form, protocol: "sftp" as const, host: " box.example.com ", port: "23", user: " u1 ", password: " pw with spaces \n", prefix: "" };
  assert.deepEqual(requestOf(box), { type: "sftp", host: "box.example.com", port: 23, user: "u1", password: " pw with spaces ", prefix: undefined });
  const key = { ...box, port: "", auth: "key" as const, privateKey: "KEY\n" };
  assert.deepEqual(requestOf(key), { type: "sftp", host: "box.example.com", user: "u1", privateKey: "KEY", prefix: undefined });
});

test("WebDAV and SMB send their own values", () => {
  const dav = { ...form, protocol: "webdav" as const, url: " http://192.168.1.5/dav/ ", vendor: "other" as const, user: "b", password: "pw" };
  assert.deepEqual(requestOf(dav), { type: "webdav", endpoint: "http://192.168.1.5/dav/", vendor: "other", user: "b", password: "pw", prefix: "a/b", privateNetwork: true });
  const smb = { ...form, protocol: "smb" as const, host: "10.0.0.5", share: "/backups/", user: "b", password: "pw", domain: "" };
  assert.deepEqual(requestOf(smb), { type: "smb", host: "10.0.0.5", share: "backups", user: "b", password: "pw", domain: undefined, prefix: "a/b" });
});

test("a target's kind in plain words", () => {
  assert.equal(kindTitle({ configured: true, kind: "sftp", host: "nas.example.com" }), "SFTP server");
  assert.equal(kindTitle({ configured: true }), "Target set");
});

test("plain http is asked for only for an http endpoint", () => {
  const http = { ...form, endpoint: " http://10.0.0.5:9000" };
  assert.equal(plainHttp(http), true);
  assert.equal(requestOf(http).privateNetwork, true);
  assert.equal(requestOf({ ...http, privateNetwork: false }).privateNetwork, undefined);
  assert.equal(plainHttp(form), false);
  assert.equal(requestOf({ ...http, endpoint: "https://10.0.0.5" }).privateNetwork, undefined);
  assert.equal(plainHttp({ ...form, protocol: "sftp", endpoint: "http://10.0.0.5" }), false);
});

test("a poll from before the operator took up the check does not end it", () => {
  const check = (state: "checking" | "passed" | "failed", at: string) => ({ state, at, target: "t", by: "ann" });
  const asked = { configured: false, check: check("checking", "2026-11-25T10:00:00.500Z") };
  const old = { configured: true, check: check("passed", "2026-11-25T10:00:00.400Z") };
  assert.equal(checking(shown(old, asked)), true);
  assert.equal(shown(old, asked)!.configured, true);
  const failed = { configured: true, check: check("failed", "2026-11-25T10:00:09Z") };
  assert.equal(shown(failed, asked), failed);
  assert.equal(shown(null, asked), asked);
  assert.equal(shown(old, null), old);
});
