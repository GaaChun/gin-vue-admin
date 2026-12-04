// 仅为文档导航提供断网提示；不缓存 HTML、静态资源或业务 API。
// 保持浏览器原有的 HTTP 缓存及更新机制，避免旧前端与新后端混用。
self.addEventListener('fetch', (event) => {
  if (event.request.mode !== 'navigate' || event.request.method !== 'GET') return

  event.respondWith(
    fetch(event.request).catch(() => new Response(
      '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>连接已断开</title><h1>暂时无法连接服务器</h1><p>请检查网络连接，然后重新加载。此应用需要联网使用。</p><button onclick="location.reload()">重新加载</button></html>',
      {
        status: 503,
        headers: {
          'Content-Type': 'text/html; charset=utf-8',
          'Cache-Control': 'no-store'
        }
      }
    ))
  )
})
