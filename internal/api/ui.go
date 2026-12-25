package api

import "net/http"

// ==================== 通用样式 ====================
const baseCSS = `<style>
:root{--bg:#0a0e27;--surface:rgba(255,255,255,.04);--border:rgba(255,255,255,.08);--text:#e2e8f0;--muted:#94a3b8;--pri:#6366f1;--pri-h:#818cf8;--acc:#06b6d4;--ok:#10b981;--err:#ef4444;--warn:#f59e0b;--r:12px}
*{box-sizing:border-box;margin:0;padding:0}
body{font-family:-apple-system,"PingFang SC","Microsoft YaHei",sans-serif;background:var(--bg);color:var(--text);min-height:100vh;line-height:1.5}
a{color:var(--acc);text-decoration:none}
input,select,button{font-family:inherit;font-size:14px;border-radius:8px;padding:10px 14px;border:1px solid var(--border);background:var(--surface);color:var(--text);outline:none;transition:.2s}
input:focus,select:focus{border-color:var(--pri);box-shadow:0 0 0 3px rgba(99,102,241,.2)}
select option{background:var(--bg);color:var(--text)}
button{cursor:pointer;background:var(--pri);color:#fff;border:none;font-weight:500;padding:10px 20px}
button:hover{background:var(--pri-h);transform:translateY(-1px)}
button.danger{background:var(--err)}button.danger:hover{background:#dc2626}
button.ghost{background:transparent;border:1px solid var(--border);color:var(--text)}
.tag{display:inline-block;padding:2px 8px;border-radius:10px;font-size:11px;font-weight:500}
.tag-ok{background:rgba(16,185,129,.15);color:var(--ok)}
.tag-err{background:rgba(239,68,68,.15);color:var(--err)}
.tag-dim{background:rgba(148,163,184,.15);color:var(--muted)}
.card{background:var(--surface);border:1px solid var(--border);border-radius:var(--r);backdrop-filter:blur(12px)}
.modal{position:fixed;inset:0;background:rgba(0,0,0,.7);display:flex;align-items:center;justify-content:center;z-index:100;padding:20px}
.modal-hidden{display:none}
.modal-body{background:#111638;border:1px solid var(--border);border-radius:14px;padding:24px;min-width:360px;max-width:640px;max-height:85vh;overflow-y:auto;box-shadow:0 20px 60px rgba(0,0,0,.5)}
@media(max-width:640px){.modal-body{min-width:auto;width:100%;margin:0 10px}}
</style>`

// ==================== 登录页 ====================
func renderLogin(w http.ResponseWriter, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	html := `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>登录 · TMDB Mirror</title>` + baseCSS + `<style>
.login-page{display:flex;align-items:center;justify-content:center;min-height:100vh;padding:20px}
.login-card{width:380px;padding:40px 32px}
.login-card h1{font-size:24px;text-align:center;margin-bottom:4px;background:linear-gradient(135deg,var(--pri),var(--acc));-webkit-background-clip:text;-webkit-text-fill-color:transparent}
.login-card p{text-align:center;color:var(--muted);font-size:13px;margin-bottom:24px}
.login-card input{width:100%;margin-bottom:14px}
.login-card button{width:100%;margin-top:6px}
.login-card .err{text-align:center;color:var(--err);font-size:13px;margin-bottom:12px}
.login-card .foot{text-align:center;margin-top:18px;font-size:13px}
.login-card .foot a{color:var(--pri)}
@media(max-width:420px){.login-card{width:100%;padding:28px 20px}}
</style></head><body>
<div class="login-page">
<form class="login-card card" method="post" action="/login">
<h1>TMDB 本地镜像</h1>
<p>请登录管理后台</p>` +
		errBlock2(errMsg) +
		`<input name="username" placeholder="用户名" autofocus required>
<input name="password" type="password" placeholder="密码" required>
<button type="submit">登录</button>
<div class="foot">没有账号？<a href="/register" id="reg-link">注册激活码</a></div>
</form></div>
<script>fetch("/api/license").then(r=>r.json()).then(d=>{if(!d.is_ultimate){var l=document.getElementById("reg-link");if(l)l.style.display="none"}}).catch(()=>{})</script></body></html>`
	w.Write([]byte(html))
}

// ==================== 注册页 ====================
func renderRegister(w http.ResponseWriter, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	html := `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>注册 · TMDB Mirror</title>` + baseCSS + `<style>
.login-page{display:flex;align-items:center;justify-content:center;min-height:100vh;padding:20px}
.login-card{width:420px;padding:40px 32px}
.login-card h1{font-size:24px;text-align:center;margin-bottom:4px;background:linear-gradient(135deg,var(--pri),var(--acc));-webkit-background-clip:text;-webkit-text-fill-color:transparent}
.login-card p{text-align:center;color:var(--muted);font-size:13px;margin-bottom:24px}
.login-card input{width:100%;margin-bottom:14px}
.login-card button{width:100%;margin-top:6px}
.login-card .err{text-align:center;color:var(--err);font-size:13px;margin-bottom:12px}
.login-card .hint{font-size:12px;color:var(--muted);margin-bottom:14px;text-align:center}
.login-card .hint code{background:rgba(6,182,212,.15);color:var(--acc);padding:2px 6px;border-radius:4px;font-size:12px}
.login-card .foot{text-align:center;margin-top:18px;font-size:13px}
.login-card .foot a{color:var(--pri)}
.login-card .plans{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:14px;justify-content:center}
.login-card .plans span{font-size:11px;background:var(--surface);border:1px solid var(--border);padding:3px 8px;border-radius:6px;color:var(--muted)}
@media(max-width:420px){.login-card{width:100%;padding:28px 20px}}
</style></head><body>
<div class="login-page">
<form class="login-card card" method="post" action="/register">
<h1>账号注册</h1>
<p>输入管理员提供的激活卡密</p>
<div class="plans"><span>月卡30天</span><span>季卡90天</span><span>半年卡180天</span><span>年卡365天</span><span>五年卡1825天</span></div>` +
		errBlock2(errMsg) +
		`<input name="username" placeholder="用户名" autofocus required>
<input name="password" type="password" placeholder="密码(≥4位)" required>
<input name="card_code" placeholder="卡密 (如 TMDB-xxxx)" required>
<div class="hint">卡密格式: <code>TMDB-</code>开头，由管理员生成</div>
<button type="submit">注册</button>
<div class="foot" id="login-foot">已有账号？<a href="/login">返回登录</a></div>
</form></div></body></html>`
	w.Write([]byte(html))
}

func renderRegisterSuccess(w http.ResponseWriter, username, apikey, plan string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	html := `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>注册成功 · TMDB Mirror</title>` + baseCSS + `<style>
.page{display:flex;align-items:center;justify-content:center;min-height:100vh;padding:20px}
.box{width:460px;padding:36px 28px;text-align:center}
.box h1{font-size:26px;margin-bottom:6px}
.box .ok-icon{font-size:48px;margin-bottom:12px}
.box .k{background:rgba(99,102,241,.12);border:1px solid var(--pri);border-radius:var(--r);padding:12px;font-family:monospace;font-size:13px;word-break:break-all;margin:14px 0;user-select:all}
.box .plan{font-size:13px;color:var(--ok);margin-bottom:4px}
.box .warn{color:var(--warn);font-size:12px;margin-top:10px}
.box a{display:inline-block;margin-top:16px;padding:10px 28px;background:var(--pri);color:#fff;border-radius:8px}
@media(max-width:480px){.box{width:100%;padding:24px 18px}}
</style></head><body>
<div class="page">
<div class="box card">
<div class="ok-icon">&#10004;</div>
<h1>注册成功</h1>
<p style="color:var(--muted);font-size:13px">` + username + ` · <span class="plan">` + plan + `</span></p>
<div class="k" id="key">` + apikey + `</div>
<div class="warn">请立即复制保存此 API Key，关闭后无法找回</div>
<a href="/login">前往登录</a>
</div></div></body></html>`
	w.Write([]byte(html))
}

// ==================== 主页(海报墙) ====================

const indexHTML = `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>TMDB 本地镜像</title>` + baseCSS + `<style>
/* layout */
.topbar{position:sticky;top:0;z-index:50;background:rgba(10,14,39,.92);backdrop-filter:blur(16px);border-bottom:1px solid var(--border);padding:0 24px;display:flex;align-items:center;gap:16px;height:56px;flex-wrap:wrap}
@media(max-width:768px){.topbar{padding:0 12px;height:auto;padding-top:10px;padding-bottom:10px;gap:8px}}
.logo{font-size:18px;font-weight:700;background:linear-gradient(135deg,var(--pri),var(--acc));-webkit-background-clip:text;-webkit-text-fill-color:transparent;white-space:nowrap}
.tabs{display:flex;gap:4px}
.tab{padding:6px 16px;border-radius:20px;cursor:pointer;font-size:13px;font-weight:500;color:var(--muted);transition:.2s;white-space:nowrap}
.tab:hover{color:var(--text)}
.tab.sel{background:var(--pri);color:#fff}
.search-box{flex:1;min-width:160px;display:flex;gap:6px}
.search-box input{flex:1;padding:7px 14px;min-width:0}
.search-box button{padding:7px 16px}
.stats-bar{color:var(--muted);font-size:12px;display:flex;gap:14px;white-space:nowrap}
.stats-bar .live{color:var(--ok);font-weight:500}
.nav-links{display:flex;gap:8px;font-size:13px}
.wall{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:16px;padding:24px}
@media(max-width:480px){.wall{grid-template-columns:repeat(auto-fill,minmax(120px,1fr));gap:10px;padding:12px}}
.poster-card{border-radius:var(--r);overflow:hidden;cursor:pointer;transition:.25s;background:var(--surface);border:1px solid var(--border)}
.poster-card:hover{transform:translateY(-6px);box-shadow:0 12px 32px rgba(99,102,241,.18);border-color:rgba(99,102,241,.3)}
.poster-card img{width:100%;aspect-ratio:2/3;object-fit:cover;display:block;background:rgba(99,102,241,.08)}
.poster-card .info{padding:10px}
.poster-card .t{font-size:13px;font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.poster-card .d{font-size:11px;color:var(--muted);margin-top:3px}
.poster-card .v{font-size:11px;color:var(--ok);margin-top:2px}
.load-more{text-align:center;padding:20px}
.load-more button{padding:10px 36px}
</style></head><body>
<header class="topbar">
<div class="logo">TMDB Mirror</div>
<div class="tabs">
<div class="tab sel" data-type="movie">电影</div>
<div class="tab" data-type="tv">剧集</div>
<div class="tab" data-type="person">人物</div>
</div>
<div class="search-box">
<input id="q" placeholder="搜索..." onkeydown="if(event.key==='Enter')doSearch()">
<button onclick="doSearch()">搜索</button>
</div>
<div class="stats-bar" id="stats">加载中...</div>
<div class="nav-links" id="nav-links">
<div style="position:relative;display:inline-block">
  <div id="user-avatar" style="width:32px;height:32px;border-radius:50%;background:var(--pri);display:flex;align-items:center;justify-content:center;font-size:14px;font-weight:700;cursor:pointer;user-select:none" onclick="toggleUserMenu()">?</div>
  <div id="user-dropdown" style="display:none;position:absolute;right:0;top:40px;background:#1a1a1a;border:1px solid var(--border);border-radius:var(--r);min-width:160px;z-index:100;overflow:hidden;box-shadow:0 8px 24px rgba(0,0,0,.6)">
    <a href="/dashboard" style="display:block;padding:10px 16px;font-size:13px;border-bottom:1px solid var(--border)">我的账号</a>
    <a href="/admin/users" class="admin-link" style="display:none;padding:10px 16px;font-size:13px;border-bottom:1px solid var(--border)">用户管理</a>
    <a href="/logout" style="display:block;padding:10px 16px;font-size:13px;color:var(--err)">登出</a>
  </div>
</div>
</div>
</header>
<div class="wall" id="wall"></div>
<div class="load-more"><button id="moreBtn" onclick="loadMore()">加载更多</button></div>
<script>
let curType='movie',curPage=0,curMode='browse',curQ='';
function posterURL(p){return p?('/t/p/w342'+p):'data:image/svg+xml,'+encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="150" height="225"><rect fill="rgba(99,102,241,.1)" width="150" height="225"/></svg>')}
function render(items,append){
  const wall=document.getElementById('wall');
  if(!append)wall.innerHTML='';
  items.forEach(it=>{
    const d=document.createElement('div');d.className='poster-card';
    d.onclick=()=>location.href='/detail?type='+it.type+'&id='+it.id;
    d.innerHTML='<img loading="lazy" src="'+posterURL(it.poster_path)+'"><div class="info"><div class="t">'+esc(it.title||'')+'</div><div class="d">'+(it.date||'')+'</div>'+(it.vote_average?'<div class="v">★'+it.vote_average.toFixed(1)+'</div>':'')+'</div>';
    wall.appendChild(d);
  });
}
function esc(s){return(s||'').replace(/&/g,'&amp;').replace(/</g,'&lt;')}
function loadMore(){
  curPage++;
  if(curMode==='search'){
    fetch('/api/search?type='+curType+'&q='+encodeURIComponent(curQ)).then(r=>r.json()).then(d=>{render(d.results,false);document.getElementById('moreBtn').style.display='none'});
  }else{
    fetch('/api/browse?type='+curType+'&page='+curPage).then(r=>r.json()).then(d=>{render(d.results,curPage>1);document.getElementById('moreBtn').style.display=d.results.length<40?'none':'inline-block'});
  }
}
function doSearch(){
  curQ=document.getElementById('q').value.trim();
  if(!curQ){curMode='browse';curPage=0;loadMore();return}
  curMode='search';curPage=0;
  fetch('/api/search?type='+curType+'&q='+encodeURIComponent(curQ)).then(r=>r.json()).then(d=>render(d.results,false));
  document.getElementById('moreBtn').style.display='none';
}
document.querySelectorAll('.tab').forEach(t=>t.onclick=()=>{
  document.querySelectorAll('.tab').forEach(x=>x.classList.remove('sel'));
  t.classList.add('sel');curType=t.dataset.type;curPage=0;curMode='browse';
  document.getElementById('q').value='';loadMore();
});
function loadStats(){
  fetch('/api/stats').then(r=>r.json()).then(d=>{
    const c=d.counts;
    document.getElementById('stats').innerHTML=
      '电影 '+fmt(c.movies)+' · 剧集 '+fmt(c.tv)+' · 人物 '+fmt(c.persons)+(d.running?' · <span class="live">爬取中</span>':'');
  });
  fetch('/api/myinfo').then(r=>r.json()).then(d=>{
    if(d&&d.role==='admin'){
      var al=document.querySelector('.admin-link');if(al)al.style.display='inline';
    }
  });
}
function toggleUserMenu(){
  var d=document.getElementById('user-dropdown');
  d.style.display=d.style.display==='block'?'none':'block';
}
document.addEventListener('click',function(e){
  var dd=document.getElementById('user-dropdown');
  var av=document.getElementById('user-avatar');
  if(dd&&av&&!av.contains(e.target)&&!dd.contains(e.target)){dd.style.display='none'}
});
function loadUserInfo(){
  fetch('/api/myinfo').then(r=>r.json()).then(d=>{
    if(d&&d.username){
      var av=document.getElementById('user-avatar');
      av.textContent=d.username.charAt(0).toUpperCase();
      av.title=d.username+' ('+d.role+')';
    }
  });
  fetch('/api/license').then(r=>r.json()).then(d=>{
    if(d&&d.is_ultimate){
      var al=document.querySelector('.admin-link');
      if(al)al.style.display='block';
    }
  });
}
function fmt(n){if(n>=1e4)return (n/1e4).toFixed(1)+'万';return n}
loadMore();loadStats();setInterval(loadStats,10000);loadUserInfo();
</script></body></html>`

// ==================== 详情页 ====================

const detailHTML = `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>详情 · TMDB Mirror</title>` + baseCSS + `<style>
.bar{display:flex;align-items:center;gap:16px;padding:14px 24px;border-bottom:1px solid var(--border)}
.bar .logo{font-size:18px;font-weight:700;background:linear-gradient(135deg,var(--pri),var(--acc));-webkit-background-clip:text;-webkit-text-fill-color:transparent}
.hero{display:flex;gap:28px;padding:24px;flex-wrap:wrap}
.hero img{width:260px;aspect-ratio:2/3;object-fit:cover;border-radius:var(--r);flex-shrink:0}
@media(max-width:640px){.hero{flex-direction:column;align-items:center}.hero img{width:200px}}
.meta{flex:1;min-width:240px}
.meta h1{font-size:28px;margin-bottom:6px}
.meta .sub{color:var(--muted);font-size:14px;margin-bottom:16px;display:flex;flex-wrap:wrap;gap:8px}
.meta .ov{line-height:1.8;color:var(--text);font-size:14px;margin-bottom:18px}
.chip{display:inline-block;background:rgba(99,102,241,.15);color:var(--pri-h);padding:3px 10px;border-radius:14px;font-size:12px;margin:0 6px 6px 0}
.sec{padding:0 24px 24px}
.sec h2{font-size:18px;color:var(--acc);margin-bottom:16px;font-weight:600}
.cast-row{display:flex;gap:14px;overflow-x:auto;padding-bottom:10px}
.person{flex:0 0 110px;text-align:center;cursor:pointer;transition:.2s}
.person:hover{transform:translateY(-4px)}
.person img{width:110px;height:155px;object-fit:cover;border-radius:8px}
.person .n{font-size:12px;margin-top:6px;font-weight:600;line-height:1.3}
.person .c{font-size:11px;color:var(--muted)}
/* season */
.season{background:var(--surface);border:1px solid var(--border);border-radius:var(--r);margin-bottom:10px;overflow:hidden}
.season-hd{display:flex;align-items:center;gap:14px;padding:12px 16px;cursor:pointer;transition:.2s}
.season-hd:hover{background:rgba(255,255,255,.03)}
.season-hd img{width:50px;height:75px;object-fit:cover;border-radius:6px}
.season-hd .st{font-weight:600;font-size:14px}
.season-hd .ss{font-size:12px;color:var(--muted)}
.season-hd .arrow{margin-left:auto;color:var(--muted);font-size:16px;transition:.2s}
.eps{padding:0 16px 12px}
.eps{display:none}.eps.open{display:block}
.ep{display:flex;gap:12px;padding:10px 0;border-top:1px solid var(--border)}
.ep img{width:140px;height:78px;object-fit:cover;border-radius:6px;flex-shrink:0}
.ep .et{font-size:13px;font-weight:600}
.ep .ed{font-size:11px;color:var(--muted);margin-top:2px}
.ep .eo{font-size:12px;color:#cbd5e1;margin-top:4px;line-height:1.6}
@media(max-width:480px){.ep{flex-direction:column}.ep img{width:100%;height:auto;aspect-ratio:16/9}}
/* film grid */
.films{display:grid;grid-template-columns:repeat(auto-fill,minmax(130px,1fr));gap:14px}
.film{cursor:pointer;transition:.2s}
.film:hover{transform:translateY(-4px)}
.film img{width:100%;aspect-ratio:2/3;object-fit:cover;border-radius:8px}
.film .ft{font-size:12px;margin-top:6px;font-weight:500;line-height:1.3}
.film .fc{font-size:11px;color:var(--muted)}
</style></head><body>
<div class="bar"><a href="/" class="logo">TMDB Mirror</a><span style="color:var(--muted);font-size:13px">/ 详情</span></div>
<div id="content"></div>
<script>
const params=new URLSearchParams(location.search);
const type=params.get('type'),id=params.get('id');
function img(p,size){return p?('/t/p/'+size+p):'data:image/svg+xml,'+encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1.5" viewBox="0 0 1 1.5"><rect fill="rgba(99,102,241,.1)" width="1" height="1.5"/></svg>')}
function esc(s){return(s||'').replace(/&/g,'&amp;').replace(/</g,'&lt;')}

fetch('/api/detail?type='+type+'&id='+id).then(r=>r.json()).then(d=>{
  if(type==='person'){renderPerson(d);return}
  renderTitle(d);
});

function renderTitle(d){
  const title=d.title||d.name||'';
  const date=d.release_date||d.first_air_date||'';
  const poster=d.poster_path;
  let genres=(d.genres||[]).map(g=>'<span class="chip">'+esc(g.name)+'</span>').join('');
  let sub=date;
  if(d.vote_average)sub+=' · ★'+d.vote_average.toFixed(1);
  if(d.runtime)sub+=' · '+d.runtime+'分钟';
  if(type==='tv')sub+=' · '+(d.number_of_seasons||0)+'季 '+(d.number_of_episodes||0)+'集';
  let html='<div class="hero"><img src="'+img(poster,'w342')+'"><div class="meta"><h1>'+esc(title)+'</h1>'+
    '<div class="sub">'+esc(sub)+'</div>'+genres+'<p class="ov">'+esc(d.overview||'暂无简介')+'</p></div></div>';

  if(type==='tv'&&d.seasons&&d.seasons.length){
    html+='<div class="sec"><h2>分季剧集</h2>';
    d.seasons.forEach(s=>{
      html+='<div class="season"><div class="season-hd" onclick="toggleSeason(this,'+s.season_number+')">'+
        '<img src="'+img(s.poster_path,'w92')+'"><div><div class="st">'+esc(s.name)+'</div>'+
        '<div class="ss">'+(s.air_date||'')+' · '+(s.episode_count||0)+'集</div></div>'+
        '<span class="arrow">▶</span></div>'+
        '<div class="eps" id="season-'+s.season_number+'"></div></div>';
    });
    html+='</div>';
  }

  const cast=(d.credits&&d.credits.cast)||(d.aggregate_credits&&d.aggregate_credits.cast)||[];
  if(cast.length){
    html+='<div class="sec"><h2>演职人员</h2><div class="cast-row">';
    cast.slice(0,30).forEach(p=>{
      let role=p.character||(p.roles&&p.roles[0]&&p.roles[0].character)||p.job||'';
      html+='<div class="person" onclick="location.href=\'/detail?type=person&id='+p.id+'\'"><img src="'+img(p.profile_path,'w185')+'"><div class="n">'+esc(p.name)+'</div><div class="c">'+esc(role)+'</div></div>';
    });
    html+='</div></div>';
  }
  document.getElementById('content').innerHTML=html;
  document.title=title+' · TMDB Mirror';
}

function toggleSeason(hd,sn){
  const box=document.getElementById('season-'+sn);
  const arrow=hd.querySelector('.arrow');
  if(box.classList.contains('open')){box.classList.remove('open');arrow.textContent='▶';return}
  box.classList.add('open');arrow.textContent='▼';
  if(box.dataset.loaded)return;
  box.innerHTML='<div style="padding:14px;color:var(--muted)">加载中...</div>';
  fetch('/api/season?id='+id+'&season='+sn).then(r=>r.json()).then(s=>{
    let h='';
    (s.episodes||[]).forEach(e=>{
      h+='<div class="ep"><img src="'+img(e.still_path,'w300')+'"><div>'+
        '<div class="et">'+e.episode_number+'. '+esc(e.name)+'</div>'+
        '<div class="ed">'+(e.air_date||'')+(e.runtime?' · '+e.runtime+'分钟':'')+(e.vote_average?' · ★'+e.vote_average.toFixed(1):'')+'</div>'+
        '<div class="eo">'+esc(e.overview||'暂无简介')+'</div></div></div>';
    });
    box.innerHTML=h||'<div style="padding:14px;color:var(--muted)">无数据</div>';
    box.dataset.loaded='1';
  });
}

function renderPerson(d){
  const poster=d.profile_path;
  let sub=[];
  if(d.known_for_department)sub.push(d.known_for_department);
  if(d.birthday)sub.push(d.birthday+(d.deathday?' - '+d.deathday:''));
  if(d.place_of_birth)sub.push(d.place_of_birth);
  let html='<div class="hero"><img src="'+img(poster,'w342')+'"><div class="meta"><h1>'+esc(d.name)+'</h1>'+
    '<div class="sub">'+esc(sub.join(' · '))+'</div><p class="ov">'+esc(d.biography||'暂无简介')+'</p></div></div>';
  const cc=d.combined_credits||{};
  let films=(cc.cast||[]).slice();
  films.sort((a,b)=>(b.popularity||0)-(a.popularity||0));
  const seen={};films=films.filter(f=>{if(seen[f.id])return false;seen[f.id]=1;return true});
  if(films.length){
    html+='<div class="sec"><h2>参演作品 ('+films.length+')</h2><div class="films">';
    films.slice(0,80).forEach(f=>{
      const t=f.title||f.name||'';
      const mt=f.media_type||(f.title?'movie':'tv');
      const yr=(f.release_date||f.first_air_date||'').slice(0,4);
      html+='<div class="film" onclick="location.href=\'/detail?type='+mt+'&id='+f.id+'\'">'+
        '<img src="'+img(f.poster_path,'w185')+'"><div class="ft">'+esc(t)+'</div>'+
        '<div class="fc">'+esc(f.character||'')+(yr?' · '+yr:'')+'</div></div>';
    });
    html+='</div></div>';
  }
  document.getElementById('content').innerHTML=html;
  document.title=d.name+' · TMDB Mirror';
}
</script></body></html>`

const adminHTML = `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>管理 · TMDB Mirror</title>` + baseCSS + `<style>
.bar{display:flex;align-items:center;gap:16px;padding:12px 24px;border-bottom:1px solid var(--border)}
.bar .logo{font-size:18px;font-weight:700;background:linear-gradient(135deg,var(--pri),var(--acc));-webkit-background-clip:text;-webkit-text-fill-color:transparent}
.body{padding:24px;max-width:1100px;margin:0 auto}
h2{font-size:18px;color:var(--acc);margin:24px 0 14px;border-bottom:1px solid var(--border);padding-bottom:8px}
.inline{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
table{width:100%;border-collapse:collapse;font-size:13px}
th,td{padding:9px 12px;text-align:left;border-bottom:1px solid var(--border)}
th{color:var(--muted);font-weight:500;font-size:12px;text-transform:uppercase}
.cell-code{font-family:monospace;font-size:12px;color:var(--acc)}
.cell-key{user-select:all;cursor:pointer}
.modal-body .inline{margin-bottom:10px}
.toast{position:fixed;bottom:20px;right:20px;background:var(--ok);color:#fff;padding:12px 24px;border-radius:var(--r);font-size:14px;z-index:200;animation:fadeIn .3s}
@keyframes fadeIn{from{opacity:0;transform:translateY(10px)}to{opacity:1;transform:none}}
@media(max-width:640px){.body{padding:12px}}
</style></head><body>
<div class="bar"><a href="/" class="logo">TMDB Mirror</a><span style="color:var(--muted);font-size:13px">/ 管理中心</span></div>
<div class="body">
<h2>创建用户</h2>
<div class="card" style="padding:16px"><div class="inline">
<input id="new-username" placeholder="用户名"><input id="new-password" type="password" placeholder="密码">
<button onclick="createUser()">创建 & 生成密钥</button></div></div>
<h2>用户列表</h2><div id="user-list"></div>
<h2>卡密管理</h2>
<div class="card" style="padding:16px">
<div class="inline" style="margin-bottom:12px">
<select id="card-plan"><option value="monthly">月卡 30天</option><option value="quarterly">季卡 90天</option><option value="semi_annual">半年卡 180天</option><option value="annual">年卡 365天</option><option value="five_year">五年卡 1825天</option><option value="">自定义/流量→</option></select>
<input id="card-days" type="number" placeholder="自定义天数" min="1" style="width:90px">
<input id="card-quota" type="number" placeholder="流量额度(次)" min="100" style="width:110px">
<input id="card-qty" type="number" value="10" min="1" max="500" style="width:80px" placeholder="数量">
<button onclick="genCards()">批量生成卡密</button></div>
<div id="cards-result"></div><div id="cards-list"></div></div></div>
<div class="modal modal-hidden" id="modal-sub"><div class="modal-body"><button class="ghost" style="float:right;padding:4px 10px" onclick="closeM(&apos;modal-sub&apos;)">&times;</button><h3 id="modal-sub-title">管理订阅</h3><div id="modal-sub-content"></div></div></div>
<div class="modal modal-hidden" id="modal-key"><div class="modal-body"><button class="ghost" style="float:right;padding:4px 10px" onclick="closeM(&apos;modal-key&apos;)">&times;</button><h3 id="modal-key-title">API 密钥</h3><div id="modal-key-content"></div></div></div>
<div id="toast" class="toast" style="display:none"></div>
<script>
function toast(msg){const t=document.getElementById("toast");t.textContent=msg;t.style.display="block";setTimeout(function(){t.style.display="none"},2500)}
function closeM(id){document.getElementById(id).classList.add("modal-hidden")}
function createUser(){const u=document.getElementById("new-username").value.trim();const p=document.getElementById("new-password").value.trim();if(!u||!p){toast("用户名和密码必填");return}fetch("/api/admin/users",{method:"POST",headers:{"Content-Type":"application/x-www-form-urlencoded"},body:"username="+encodeURIComponent(u)+"&password="+encodeURIComponent(p)+"&role=user"}).then(r=>r.json()).then(d=>{if(d.error){toast(d.error);return}toast("创建成功！");document.getElementById("new-username").value="";document.getElementById("new-password").value="";loadUsers()})}
function loadUsers(){fetch("/api/admin/users").then(r=>r.json()).then(users=>{if(!Array.isArray(users))return;var h="<div class=card style=overflow-x:auto><table><tr><th>ID</th><th>用户名</th><th>角色</th><th>订阅</th><th>过期</th><th>操作</th></tr>";users.forEach(u=>{var sub=u.active_sub?"<span class=tag tag-ok>"+u.active_sub.plan+"</span>":"<span class=tag tag-dim>无</span>";var exp=u.active_sub?new Date(u.active_sub.end_date*1000).toLocaleDateString("zh-CN"):"-";h+="<tr><td>"+u.id+"</td><td>"+u.username+"</td><td>"+u.role+"</td><td>"+sub+"</td><td>"+exp+"</td><td><button class=ghost onclick=openSub("+u.id+",\""+u.username+"\")>订阅</button> <button class=ghost onclick=openKeys("+u.id+",\""+u.username+"\")>密钥</button> <button class=\"ghost danger\" onclick=delUser("+u.id+")>删除</button></td></tr>"});h+="</table></div>";document.getElementById("user-list").innerHTML=h})}
function openSub(uid,uname){document.getElementById("modal-sub-title").textContent="订阅管理 - "+uname;fetch("/api/admin/subscription?user_id="+uid).then(r=>r.json()).then(subs=>{var h="<div class=inline><select id=sub-plan>";[{v:"monthly",t:"月卡30天"},{v:"quarterly",t:"季卡90天"},{v:"semi_annual",t:"半年卡180天"},{v:"annual",t:"年卡365天"},{v:"five_year",t:"五年卡1825天"},{v:"",t:"自定义/流量→"}].forEach(p=>h+="<option value="+p.v+">"+p.t+"</option>");h+="</select><input id=sub-days type=number placeholder=自定义天数 min=1 style=width:90px><input id=sub-quota type=number placeholder=流量额度(次) min=100 style=width:110px><button class=ghost style=background:var(--ok);color:#fff;border:none onclick=addSub("+uid+")>创建</button></div>";if(subs&&subs.length){h+="<table><tr><th>套餐</th><th>开始</th><th>结束</th><th>配额</th><th>状态</th><th></th></tr>";subs.forEach(s=>{h+="<tr><td>"+s.plan+"</td><td>"+new Date(s.start_date*1000).toLocaleDateString("zh-CN")+"</td><td>"+new Date(s.end_date*1000).toLocaleDateString("zh-CN")+"</td><td>"+(s.quota_total>0?s.quota_used+"/"+s.quota_total:"-")+"</td><td><span class=tag "+(s.status=="active"?"tag-ok":"tag-dim")+">"+s.status+"</span></td><td>"+(s.status=="active"?"<button class=\"ghost danger\" onclick=cancelSub("+s.id+")>取消</button>":"")+"</td></tr>"});h+="</table>"}else{h+="<p style=color:var(--muted);margin-top:12px>暂无订阅</p>"}document.getElementById("modal-sub-content").innerHTML=h;document.getElementById("modal-sub").classList.remove("modal-hidden")})}
function addSub(uid){const p=document.getElementById("sub-plan").value;const d=document.getElementById("sub-days").value||0;const q=document.getElementById("sub-quota").value||0;fetch("/api/admin/subscription",{method:"POST",headers:{"Content-Type":"application/x-www-form-urlencoded"},body:"user_id="+uid+"&plan="+p+"&days="+d+"&quota="+q}).then(r=>r.json()).then(d=>{toast("已创建");openSub(uid,"");loadUsers()})}
function cancelSub(id){if(confirm("取消?"))fetch("/api/admin/subscription?id="+id,{method:"DELETE"}).then(()=>{closeM("modal-sub");loadUsers()})}
function openKeys(uid,uname){document.getElementById("modal-key-title").textContent="密钥 - "+uname;fetch("/api/admin/keys?user_id="+uid).then(r=>r.json()).then(keys=>{var h="<button class=ghost style=background:var(--ok);color:#fff;border:none;margin-bottom:10px onclick=newKey("+uid+")>生成新密钥</button>";if(keys&&keys.length){keys.forEach(k=>{h+="<div class=card style=padding:12px;margin-bottom:8px><div class=cell-code style=word-break:break-all>"+k.key+"</div><div style=font-size:11px;color:var(--muted);margin-top:4px>"+k.name+" · "+new Date(k.created_at*1000).toLocaleDateString("zh-CN")+" · 最后:"+(k.last_validated_at?new Date(k.last_validated_at*1000).toLocaleDateString("zh-CN"):"从未")+"</div><button class=\"ghost danger\" style=margin-top:6px onclick=delKey("+k.id+")>删除</button></div>"})}else{h+="<p style=color:var(--muted)>暂无密钥</p>"}document.getElementById("modal-key-content").innerHTML=h;document.getElementById("modal-key").classList.remove("modal-hidden")})}
function newKey(uid){fetch("/api/admin/keys?user_id="+uid,{method:"POST",headers:{"Content-Type":"application/x-www-form-urlencoded"},body:"name=新建"}).then(r=>r.json()).then(d=>{toast("密钥已生成");openKeys(uid,"")})}
function delKey(id){if(confirm("删除?")){fetch("/api/admin/keys?id="+id,{method:"DELETE"});closeM("modal-key")}}
function delUser(id){if(confirm("删除用户?"))fetch("/api/admin/user?id="+id,{method:"DELETE"}).then(()=>loadUsers())}
function genCards(){const plan=document.getElementById("card-plan").value;const qty=document.getElementById("card-qty").value;const days=document.getElementById("card-days").value||0;const quota=document.getElementById("card-quota").value||0;fetch("/api/admin/cards",{method:"POST",headers:{"Content-Type":"application/x-www-form-urlencoded"},body:"plan="+plan+"&qty="+qty+"&days="+days+"&quota="+quota}).then(r=>r.json()).then(d=>{if(d.error){toast(d.error);return}var h="<div class=card style=padding:12px;margin-top:10px;max-height:200px;overflow-y:auto>";d.codes.forEach(c=>h+="<div class=cell-code>"+c+"</div>");h+="</div>";document.getElementById("cards-result").innerHTML=h;loadCards()})}
function loadCards(){fetch("/api/admin/cards").then(r=>r.json()).then(d=>{var h="<p style=font-size:12px;color:var(--muted);margin-top:8px>未使用: "+d.unused+" · 已使用: "+d.used+"</p>";if(d.codes&&d.codes.length){h+="<div class=card style=overflow-x:auto;margin-top:8px><table><tr><th>卡密</th><th>套餐</th><th>天数</th><th>配额</th><th>状态</th><th>使用者</th><th>使用时间</th></tr>";d.codes.forEach(c=>{h+="<tr><td class=cell-code>"+c.code+"</td><td>"+c.plan+"</td><td>"+(c.days>0?c.days+"天":"-")+"</td><td>"+(c.quota>0?c.quota+"次":"-")+"</td><td><span class=\"tag "+(c.status=="unused"?"tag-ok":"tag-dim")+"\">"+c.status+"</span></td><td>"+(c.used_by||"-")+"</td><td>"+(c.used_at?new Date(c.used_at*1000).toLocaleDateString("zh-CN"):"-")+"</td></tr>"});h+="</table></div>"}document.getElementById("cards-list").innerHTML=h})}
loadUsers();loadCards();
</script></body></html>`

func errBlock2(msg string) string {
	if msg == "" { return "" }
	return "<div class=err>" + msg + "</div>"
}

const dashboardHTML = `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>我的账号 · TMDB Mirror</title>` + baseCSS + `<style>
.page{padding:24px;max-width:700px;margin:0 auto}
h1{font-size:22px;margin-bottom:6px}
.ak-card{background:rgba(99,102,241,.08);border:1px solid var(--pri);border-radius:var(--r);padding:14px;margin-bottom:10px;word-break:break-all}
.ak-card .k{font-family:monospace;font-size:13px;user-select:all;color:var(--acc)}
.ak-card .m{font-size:11px;color:var(--muted);margin-top:4px}
.sub-item{display:flex;justify-content:space-between;align-items:center;padding:10px 14px;border:1px solid var(--border);border-radius:8px;margin-bottom:8px}
.bar-top{display:flex;align-items:center;gap:16px;padding:12px 24px;border-bottom:1px solid var(--border);margin-bottom:20px}
.bar-top .logo{font-size:18px;font-weight:700;background:linear-gradient(135deg,var(--pri),var(--acc));-webkit-background-clip:text;-webkit-text-fill-color:transparent}
@media(max-width:480px){.page{padding:12px}}
</style></head><body>
<div class="bar-top"><a href="/" class="logo">TMDB Mirror</a><span style="color:var(--muted);font-size:13px">/ 我的账号</span><a href="/logout" style="margin-left:auto;font-size:13px;color:var(--err)">登出</a></div>
<div class="page" id="app">
<p style="color:var(--muted)">加载中...</p>
</div>
<script>
function esc(s){return(s||"").replace(/&/g,"&amp;").replace(/</g,"&lt;")}
fetch("/api/myinfo").then(r=>r.json()).then(d=>{
  if(d.error){document.getElementById("app").innerHTML="<p style=color:var(--err)>"+d.error+"</p>";return}
  var h="<h1>"+esc(d.username)+"</h1>";
  h+="<p style=color:var(--muted);font-size:13px;margin-bottom:16px>角色: "+d.role+" · 注册: "+new Date(d.created_at*1000).toLocaleDateString("zh-CN")+"</p>";

  var sub=d.active_sub;
  if(d.role==='admin'){
    h+='<h2 style=font-size:16px;color:var(--ok);margin:16px 0 10px>密钥永久有效</h2>';
  }else if(sub){
    h+="<h2 style=font-size:16px;color:var(--acc);margin-bottom:10px>当前订阅</h2>";
    h+="<div class=sub-item><div><strong>"+sub.plan+"</strong><br><span style=font-size:12px;color:var(--muted)>"+new Date(sub.start_date*1000).toLocaleDateString("zh-CN")+" - "+new Date(sub.end_date*1000).toLocaleDateString("zh-CN")+"</span></div><span class=\"tag tag-ok\">有效</span></div>";
  }else{
    h+="<p style=color:var(--err);margin-bottom:16px>无有效订阅，API 调用可能受限</p>";
  }

  h+="<h2 style=font-size:16px;color:var(--acc);margin:20px 0 10px>API 密钥</h2>";
  var keys=d.api_keys||[];
  if(keys.length){
    keys.forEach(k=>{
      h+="<div class=ak-card><div class=k>"+k.key+"</div><div class=m>"+k.name+" · "+new Date(k.created_at*1000).toLocaleDateString("zh-CN")+(k.last_validated_at?" · 最后使用: "+new Date(k.last_validated_at*1000).toLocaleDateString("zh-CN"):"")+"</div></div>";
    });
  }else{
    h+="<p style=color:var(--muted)>暂无 API 密钥，请联系管理员</p>";
  }
  if(d.role==='admin'){
    h+='<button class="ghost danger" style="margin-top:10px" onclick="rekeyAdmin()">更改密钥（旧密钥将失效）</button>';
  }

  if(d.subscriptions&&d.subscriptions.length>1){
    h+="<h2 style=font-size:16px;color:var(--acc);margin:20px 0 10px>历史订阅</h2>";
    d.subscriptions.forEach(s=>{
      h+="<div class=sub-item><div><strong>"+s.plan+"</strong><br><span style=font-size:12px;color:var(--muted)>"+new Date(s.start_date*1000).toLocaleDateString("zh-CN")+" - "+new Date(s.end_date*1000).toLocaleDateString("zh-CN")+"</span></div><span class=\"tag tag-dim\">"+s.status+"</span></div>";
    });
  }
  document.getElementById("app").innerHTML=h;
});
function rekeyAdmin(){
  if(!confirm("确认更改管理员密钥？\n\n旧密钥将立即失效，请确保已复制新密钥！"))return;
  fetch("/api/admin/rekey",{method:"POST"}).then(r=>r.json()).then(d=>{
    if(d.error){alert(d.error);return}
    alert("新密钥已生成，请立即复制保存！\n\n"+d.api_key+"\n\n"+d.warning);
    location.reload();
  });
}
</script></body></html>`
