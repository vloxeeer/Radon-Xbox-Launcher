// xbox/xbox-routes.js
//
// Optional Radon web-server extension for the Xbox One Roblox client
// (vendor/XboxClient2016.zip). Radon already implements Game/PlaceLauncher.ashx
// and returns a valid join for the Xbox client's `request=RequestGame` call (the
// client only adds a `gamerTag` query the stock handler ignores), so the Xbox
// client joins a Radon-hosted RCC game the moment its traffic reaches this server.
//
// This module only adds the *join-config* endpoint the client can fetch to learn
// its BaseUrl, plus a health-check. It does NOT change any stock behaviour.
//
// Mount it by adding, right after `const routes = require('./lib/routes');` in
// Webserver/node/server.js:
//
//     require('../../xbox/xbox-routes.js')(routes, { basePort: 80 });
//
// (basePort is only used as a fallback when the request has no Host header.)
module.exports = function xboxRoutes(routes, opts) {
  opts = opts || {};
  const basePort = opts.basePort || 80;

  // The Xbox client reads its BaseUrl from a config blob shaped like:
  //     { "BaseUrl": "http://<server>/"
  // We synthesise it from the request's own Host so it always points back at
  // whatever hostname the client used to reach us (which DNS redirects to us).
  async function serveJoin(ctx) {
    const host = (ctx.req && ctx.req.headers && ctx.req.headers.host) || `127.0.0.1:${basePort}`;
    const base = `http://${host}/`;
    const body = `{ "BaseUrl": "${base}" }\n`;
    routes.send(ctx, 200, {
      'Content-Type': 'text/plain; charset=utf-8',
      'Cache-Control': 'no-store',
    }, body);
  }

  async function status(ctx) {
    const body = JSON.stringify({
      ok: true,
      product: 'xbox-one-client',
      note: 'Xbox One UWP client -> Radon bridge is mounted.',
    });
    routes.send(ctx, 200, {
      'Content-Type': 'application/json',
      'Cache-Control': 'no-store',
    }, body);
  }

  routes.ROUTES.push([/^\/xbox\/join\.lua$/i, serveJoin]);
  routes.ROUTES.push([/^\/join\.lua$/i, serveJoin]);
  routes.ROUTES.push([/^\/xbox\/status$/i, status]);
  console.log('[xbox] bridge routes mounted (/xbox/join.lua, /join.lua, /xbox/status)');
};
