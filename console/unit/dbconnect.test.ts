// The ways a client outside the cell connects, per engine and tool (E-418).
import { test } from "node:test";
import assert from "node:assert/strict";
import { connection, toolFor, type Engine } from "../src/lib/dbconnect.ts";

const login = (engine: Engine) => ({ engine, host: "cell.mesh.internal", port: 3307, database: "shop", user: "outside_bi", password: "pw" });

test("each engine's JDBC URL encrypts without checking the certificate", () => {
  assert.equal(connection(login("postgres"), "jdbc").text, "jdbc:postgresql://cell.mesh.internal:3307/shop?sslmode=require&user=outside_bi&password=pw");
  assert.equal(connection(login("mariadb"), "jdbc").text, "jdbc:mariadb://cell.mesh.internal:3307/shop?sslMode=trust&user=outside_bi&password=pw");
  assert.equal(connection(login("mysql"), "jdbc").text, "jdbc:mysql://cell.mesh.internal:3307/shop?sslMode=REQUIRED&user=outside_bi&password=pw");
});

test("links, commands and fields name the address with its port", () => {
  assert.equal(connection(login("mariadb"), "link").text, "mysql://outside_bi:pw@cell.mesh.internal:3307/shop?ssl-mode=REQUIRED");
  assert.equal(connection(login("mysql"), "cli").text, "mysql -h cell.mesh.internal -P 3307 -u outside_bi -p --ssl-mode=REQUIRED shop");
  assert.deepEqual(connection(login("mysql"), "fields").fields?.[0], ["Server", "cell.mesh.internal:3307"]);
});

test("the tool follows the client's name, the fields by default", () => {
  assert.equal(toolFor("power-bi"), "fields");
  assert.equal(toolFor("dbeaver"), "jdbc");
  assert.equal(toolFor("anna-metabase"), "jdbc");
  assert.equal(toolFor("etl"), "link");
  assert.equal(toolFor("whatsapp"), "fields");
});
