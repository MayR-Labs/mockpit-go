(function(){let e=document.createElement(`link`).relList;if(e&&e.supports&&e.supports(`modulepreload`))return;for(let e of document.querySelectorAll(`link[rel="modulepreload"]`))t(e);new MutationObserver(e=>{for(let n of e)if(n.type===`childList`)for(let e of n.addedNodes)e.tagName===`LINK`&&e.rel===`modulepreload`&&t(e)}).observe(document,{childList:!0,subtree:!0});function t(e){var t;if(e.ep)return;e.ep=!0;let n=(t={},e.integrity&&(t.integrity=e.integrity),e.referrerPolicy&&(t.referrerPolicy=e.referrerPolicy),t.credentials=e.crossOrigin===`use-credentials`?`include`:e.crossOrigin===`anonymous`?`omit`:`same-origin`,t);fetch(e.href,n)}})();var e,t,n,r,i,a,o,s,c,l,u=Symbol.for(`pv`),d={},f=[],p=/^m(i|n|o|s|text|space)$/,m=Array.isArray,h=f.slice,g=Object.assign;function _(e){e&&e.parentNode&&e.remove()}function v(n,r,i,a,o){var s={type:n,props:r,key:i,ref:a,__k:null,__:null,__b:0,__e:null,__c:null,constructor:u,__v:o||++t,__i:-1,__u:0};return!o&&e.vnode&&e.vnode(s),s}function y(e){return e.children}function b(e,t){this.props=e,this.context=t,this.__g=0}function x(e,t){if(t!=null){for(var n;t<e.__k.length;t++)if((n=e.__k[t])&&n.__e)return n.__e;if(typeof e.type!=`function`||e.props.__P)return null}return e.__&&x(e.__,e.__i+1)}function S(t){(8&t.__g||(t.__g|=8,n.push(t),i++))&&r==e.debounceRendering||((r=e.debounceRendering)||queueMicrotask)(C)}function C(){try{for(var t,o,s,c,l,d,f,p=1;n.length;)if(e.__k&&e.__k(),n.length>p&&n.sort(a),t=n.shift(),p=n.length,t&&8&t.__g&&(l=t.__P)&&(c=(o=t.__v).__e,d=[],f=[],(s=g({constructor:u},o)).__v=o.__v+1,e.vnode&&e.vnode(s),A(l,s,o,t.__n,l.namespaceURI,32&o.__u?[c]:null,d,c||x(o),32&o.__u,f),s.__v=o.__v,s.__.__k[s.__i]=s,M(d,s,f),o.__=o.__e=null,s.__e!=c))for(;(s=s.__)&&s.__c&&!s.props.__P;)s.__e=null,s.__k.some(function(e){return e&&(s.__e=e.__e)})}finally{(i=n.length)&&(r||queueMicrotask)(C)}}function ee(e,t,n,r,i,a,o,s,c,l,u){var p,h,g,_,v,y,b,x=r.__k||f;for(m(t)||(t=[t]),c=w(n,t,x,c,y=t.length),p=0;p<y;p++)(g=n.__k[p])!=null&&(h=~g.__i&&x[g.__i]||d,g.__i=p,b=A(e,g,h,i,a,o,s,c,l,u),_=g.__e,(h.ref!=g.ref||8&h.__u)&&(h.ref&&N(h.ref,null,g,h),g.ref&&u.push(g.ref,g.__c||_,g)),v||=_,!(4&g.__u)||g.__v&&c&&c==h.__e&&typeof g.type==`function`?typeof g.type==`function`&&b!==void 0?c=b:_&&(c=_.nextSibling):c=T(g,c,e,!h.__v),h.__&&(h.__=h.__e=null),g.__u&=-21);return n.__e=v,c}function w(e,t,n,r,i){var a,o,s,c,l,d,f,p,h,g=n.length,_=g,b=0,S=0,C=e.__k=Array(i);for(a=0;a<i;a++)(o=t[a])!=null&&typeof o!=`boolean`&&typeof o!=`function`?(typeof o!=`object`||o.constructor===String?o=C[a]=v(null,o):m(o)?o=C[a]=v(y,{children:o}):o.constructor===u&&o.__b?o=C[a]=v(o.type,o.props,o.key,o.ref,o.__v):C[a]=o,c=a+b,o.__=e,o.__b=e.__b+1,s=null,~(l=o.__i=E(o,n,c,_))&&(_--,(s=n[l])&&(s.__u|=2)),s&&s.__v?(o.__u|=16,l==c-1?b--:l==c+1?b++:l!=c&&(l>c?b--:b++,S=1)):(~l||(i>g?b--:i<g&&b++),typeof o.type!=`function`&&(o.__u|=4))):C[a]=null;if(S){for(d=[],f=[],a=0;a<i;a++)if((o=C[a])&&16&o.__u){for(b=0,p=d.length;b<p;)d[h=b+p>>1]<o.__i?b=h+1:p=h;d[b]=o.__i,f[a]=b+1}for(b=d.length;a--;)f[a]&&(f[a]==b?b--:C[a].__u|=4)}if(_)for(a=0;a<g;a++)!(s=n[a])||2&s.__u||(s.__e==r&&(r=x(s)),re(s,s));return r}function T(e,t,n,r){var i,a,o,s,c;if(typeof e.type==`function`){if(e.props.__P)return t;if(i=e.__k)for(a=0;a<i.length;a++)(o=i[a])&&(o.__=e,t=T(o,t,n,!1));return t}for(t&&!t.parentNode&&(t=x(e))&&!t.parentNode&&(t=null),s=e.__e,c=t;c&&c.nodeType==8;)c=c.nextSibling;for(s!=c&&(!r&&n.moveBefore&&s.parentNode?n.moveBefore(s,t):n.insertBefore(s,t||null)),t=s;(t&&=t.nextSibling)&&t.nodeType==8&&!t.data.startsWith(`$s`););return t}function E(e,t,n,r){var i,a=e.key,o=e.type,s=t[n],c=s&&!(2&s.__u);if(s===null&&a==null||c&&a==s.key&&o==s.type)return n;if(r>+!!c){for(i=n-1;i>=0;i--)if((s=t[i])&&!(2&s.__u)&&a==s.key&&o==s.type)return i;for(i=n+1;i<t.length;i++)if((s=t[i])&&!(2&s.__u)&&a==s.key&&o==s.type)return i}return-1}function D(e,t,n){n??=``,t[0]==`-`?e.setProperty(t,n):e[t]=n}function O(e,t,n,r,i){var a,o;if(t==`style`){if(typeof n==`string`)e.style.cssText=n;else{if(typeof r==`string`&&(e.style.cssText=r=``),r)for(t in r)n&&t in n||D(e.style,t);if(n)for(t in n)r&&n[t]===r[t]||D(e.style,t,n[t])}}else if(t[0]==`o`&&t[1]==`n`)typeof n!=`function`&&(n=null),(e.__e||={})[t]=n,n&&typeof r==`function`||(o=l[t]||(l[t]=k(t)),(e.__a||={})[t]=c,a=t!=(t=t.replace(s,`$1`)),(t=t.slice(2))[0]<`a`&&(t=t.toLowerCase()),n?e.addEventListener(t,o,a):e.removeEventListener(t,o,a));else{if(i==`http://www.w3.org/2000/svg`)t=t.replace(/xlink(H|:h)/,`h`).replace(/sName$/,`s`);else if(t!=`width`&&t!=`height`&&t!=`href`&&t!=`list`&&t!=`form`&&t!=`tabIndex`&&t!=`download`&&t!=`rowSpan`&&t!=`colSpan`&&t!=`role`&&t!=`popover`&&t in e)try{e[t]=n??``;return}catch{}if(typeof n==`function`)return;n==null||!1===n&&t[4]!=`-`?e.removeAttribute(t):e.setAttribute(t,t==`popover`&&n==1?``:n)}}function k(t){return function(n){var r=this.__e;if(r){if(r=r[t],n[o]==null)n[o]=c++;else if(n[o]<this.__a[t])return;return r(e.event?e.event(n):n)}}}function A(t,n,r,i,a,o,s,c,l,d){var p,m,h,v,S,C,w,T,E,D,O,k,A,M,N,P,F,I,L=n.type;if(n.constructor!==u)return null;128&r.__u&&(l=32&r.__u,p=r.__c.__z)&&(n.__u|=l,m=o=[],p.nodeType==8?c=j(p,o):o.push(p),c=o[0]||c),(p=e.__b)&&p(n);e:if(typeof L==`function`){h=s.length;try{if(T=n.props,E=(p=L.prototype)&&p.render,D=(p=L.contextType)&&i[p.__c],O=p?D?D.props.value:p.__:i,(v=r.__c)?(n.__c=v,2&v.__g&&(v.__g|=1)):(E?n.__c=v=new L(T,O):(n.__c=v=new b(T,O),v.constructor=L,v.render=ie),D&&D.sub(v),v.state||(v.state={}),v.__n=i,v.__g|=8,v.__h=[],v.__k=[]),E&&(v.__s||(v.__s=v.state),L.getDerivedStateFromProps&&(v.__s==v.state&&(v.__s=g({},v.__s)),g(v.__s,L.getDerivedStateFromProps(T,v.__s)))),S=v.props,C=v.state,v.__v=n,r.__c){if(T!==S&&E&&!L.getDerivedStateFromProps&&v.componentWillReceiveProps&&v.componentWillReceiveProps(T,O),n.__v==r.__v&&!(8&v.__g)||!(4&v.__g)&&v.shouldComponentUpdate&&!1===v.shouldComponentUpdate(T,v.__s,O)){n.__v!=r.__v&&(v.props=T,v.state=v.__s,v.__g&=-9),n.__e=r.__e,n.__k=r.__k,n.__k.some(function(e){e&&(e.__=n)}),f.push.apply(v.__h,v.__k),v.__k=[],v.__h.length&&s.push(v),c=x(r);break e}v.componentWillUpdate&&v.componentWillUpdate(T,v.__s,O),E&&v.componentDidUpdate&&v.__h.push(function(){v.componentDidUpdate(S,C,w)})}else E&&!L.getDerivedStateFromProps&&v.componentWillMount&&v.componentWillMount(),E&&v.componentDidMount&&v.__h.push(v.componentDidMount);v.context=O,v.props=T,v.__P=t,v.__g&=-5,k=e.__r,A=E?1:25;do v.__g&=-9,k&&k(n),p=v.render(v.props,v.state=v.__s,v.context);while(8&v.__g&&--A);E&&(f.push.apply(v.__h,v.__k),v.__k=[]),v.state=v.__s,v.getChildContext&&(i=g({},i,v.getChildContext())),E&&r.__c&&v.getSnapshotBeforeUpdate&&(w=v.getSnapshotBeforeUpdate(S,C)),M=p&&p.type===y&&p.key==null?p.props.children:p,T.__P&&(p=c,a=(t=T.__P).namespaceURI,l=o=null,r.props&&r.props.__P!=t&&(r.__k.some(function(e){e&&re(e,e)}),r.__k=null),c=r.__k&&x(r,0)),c=ee(t,M,n,r,i,a,o,s,c,l,d),T.__P&&(n.__e=null,c=p),n.__u&=-161,m&&m.some(_),v.__h.length&&s.push(v),1&v.__g&&(v.__g&=-4)}catch(t){if(s.length=h,n.__v=null,l||o){if(t&&t.then){if(n.__u|=128|l,o){for(~(F=o.indexOf(c||void 0))||(F=o.length);(I=o[F-1])&&I.nodeType==8;)F--;for(;F<o.length;F++)if(I=o[F]){if(o[F]=null,N){if(I==P)break}else{if(I.nodeType!=8)break;I.data.startsWith(`$s`)&&(P=j(N=I))}}}if(!N){for(;c&&c.nodeType==8&&c.nextSibling;)c=c.nextSibling;N=c}(p=j(N=n.__c.__z||(n.__c.__z=N)))?(n.__e=N,c=p):n.__e=c,c&&=c.nextSibling}else o&&o.some(_)}else n.__e=r.__e;n.__k||=r.__k||[],n.__k.some(function(e){e&&(e.__=n)}),t&&t.then||te(n),(p=r.__c)&&p.__v!=n&&((n.__c=p).__v=n),e.__e(t,n,r)}}else c=n.__e=ne(r.__e,n,r,i,a,o,s,l,d,t);return(p=e.diffed)&&p(n),c}function j(e,t){if(e&&e.nodeType==8&&e.data.startsWith(`$s`))for(var n=1;e=e.nextSibling;){if(e.nodeType==8){if(e.data.startsWith(`$s`))n++;else if(e.data.startsWith(`/$s`)&&!--n)return e}t&&t.push(e)}}function te(e){e&&(e.__c&&(e.__c.__g|=4),e.__k&&e.__k.some(te))}function M(t,n,r){for(var i=0;i<r.length;)N(r[i++],r[i++],r[i++]);e.__c&&e.__c(n,t),t.some(function(n){try{t=n.__h,n.__h=[],t.some(function(e){e.call(n)})}catch(t){e.__e(t,n.__v)}})}function ne(t,n,r,i,a,o,s,c,l,u){var f,m,g,v,y,b,S,C,w=r.props||d,T=n.props,E=n.type;if(E==`svg`?a=`http://www.w3.org/2000/svg`:E==`math`?a=`http://www.w3.org/1998/Math/MathML`:a||=`http://www.w3.org/1999/xhtml`,o){for(f=0;f<o.length;f++)if((y=o[f])&&(E?y.localName==E:y.nodeType==3)){t=y,o[f]=null;break}}if(!t){if(C=u.ownerDocument||document,!E)return C.createTextNode(T);t=C.createElementNS(a,E,T.is?T:u),c&&=(e.__m&&e.__m(n,o),!1),o=null}if(E){if(u=E==`template`&&t.content||t,o=E==`textarea`&&T.defaultValue!=null?null:o&&h.call(u.childNodes),!c&&o)for(w={},f=0;f<t.attributes.length;f++)w[(y=t.attributes[f]).name]=y.value;for(f in w)y=w[f],f==`dangerouslySetInnerHTML`?g=y:f==`children`||f in T||f==`value`&&`defaultValue`in T||f==`checked`&&`defaultChecked`in T||O(t,f,null,y,a);for(f in T)y=T[f],f==`children`?v=y:f==`dangerouslySetInnerHTML`?m=y:f==`value`?b=y:f==`checked`?S=y:c&&typeof y!=`function`||w[f]===y||O(t,f,y,w[f],a);m?(c||g&&(m.__html==g.__html||m.__html==t.innerHTML)||(t.innerHTML=m.__html),n.__k=[]):(g&&(t.textContent=``),(E==`foreignObject`||a==`http://www.w3.org/1998/Math/MathML`&&p.test(E))&&(a=`http://www.w3.org/1999/xhtml`),ee(u,v,n,r,i,a,o,s,o?o[0]:r.__k&&x(r,0),c,l),o&&o.some(_)),c&&E!=`textarea`||(f=`value`,E==`progress`&&b==null?t.removeAttribute(f):b==null||b===t[f]&&(E!=`progress`||b)||O(t,f,b,w[f],a),f=`checked`,S!=null&&S!=t[f]&&O(t,f,S,w[f],a))}else w===T||c&&t.data==T||(t.data=T);return t}function N(t,n,r,i){try{typeof t==`function`?n?n.__x=t(n)||1:(i&&=i.__c||i.__e)&&(n=i.__x)&&(i.__x=null,typeof n==`function`?n():t(null)):t.current=n}catch(t){e.__e(t,r)}}function re(t,n,r){var i,a,o,s;if(e.unmount&&e.unmount(t),!(i=t.ref)||i.current&&i.current!=t.__e||N(i,null,n,t),i=t.__c){if(i.componentWillUnmount)try{i.componentWillUnmount()}catch(t){e.__e(t,n)}i.__P=i.__n=null}if(i=t.__k)for(s=0;s<i.length;s++)i[s]&&re(i[s],n,typeof t.type!=`function`||r&&!t.props.__P);r||((i=t.__c)&&(i=i.__z)&&(a=j(i,o=[]))&&(i==t.__e&&o.some(_),_(a),_(i)),_(t.__e)),t.__e=t.__c=t.__=null}function ie(e,t,n){return this.constructor(e,n)}e={__e:function(e,t,n,r){for(var a,o,s;t=t.__;)if((a=t.__c)&&(t=a.__v)&&!(1&a.__g)){a.__g|=4;try{if((s=(o=a.constructor)&&o.getDerivedStateFromError)&&a.setState(o.getDerivedStateFromError(e)),a.componentDidCatch&&(a.componentDidCatch(e,r||{}),s=1),s&&8&a.__g)return void(a.__g|=2)}catch(t){e=t}}throw i=0,e}},t=0,b.prototype.setState=function(e,t){var n=this.__s;n&&n!=this.state||(n=this.__s=g({},this.state)),typeof e==`function`&&(e=e(g({},n),this.props)),e&&(g(n,e),this.__v&&(t&&this.__k.push(t),S(this)))},b.prototype.forceUpdate=function(e){this.__v&&(this.__g|=4,e&&this.__h.push(e),S(this))},b.prototype.render=y,n=[],i=0,a=function(e,t){return e.__v.__b-t.__v.__b},o=Symbol(),s=/(PointerCapture)$|Capture$/i,c=0,l={};var P,F,I,L=Object.is,R=0,ae=[],z=[],B=e,oe=B.__r,se=B.diffed,ce=B.__c,le=B.unmount;function ue(e){var t=P++;B.__h&&B.__h(F,t,R||e),R=0;var n=F.__H||(F.__H={__:[],__h:[]});return n.__[t]||(n.__[t]={})}function V(e){return R=1,de(ct,e)}function de(e,t,n){var r,i=ue(2);return i.t=e,i.__c||(i.__=[n?n(t):ct(void 0,t),function(e){var t=(i.__N||i.__)[0],n=i.t(t,e);L(t,n)||(i.__N=[n,i.__[1]],i.__c.setState({}))}],i.__c=F,F.__f||(F.__f=!0,F.shouldComponentUpdate=(r=F.shouldComponentUpdate,function(e,t,n){var i=this.__H;if(!i)return!0;var a=!1,o=this.props!=e;if(i.__.some(function(e){e.__N&&(a=!0,L(e.__[0],e.__N[0])||(o=!0))}),r){var s=r.call(this,e,t,n);return a?s||o:s}return!a||o}))),i.__}function H(e,t){var n=ue(3);!B.__s&&st(n.__H,t)&&(n.__P=!0,n.__=e,n.u=t,F.__H.__h.push(n))}function et(e,t){var n=ue(7);return st(n.__H,t)&&(n.__=e(),n.__H=t),n.__}function tt(e){for(var t,n=[],r=function(){try{U(t)}catch(r){e?B.__e(r,{__:(t=t.__P)&&t.__v}):(t.__c=function(){throw r},n.push(t))}};t=z.shift();)r();z=n}function nt(){var e;do for(tt(1);e=ae.shift();){var t=e.__H;if(e.__P&&t)try{t.__h.some(U),t.__h.some(ot),t.__h=[]}catch(n){t.__h=[],B.__e(n,e.__v)}}while(z.length)}B.__k=tt,B.__r=function(e){oe&&oe(e);var t=e.__c,n=t.__H;n&&(F==t?t.__h=[]:(n.__h.some(U),n.__h.some(ot)),n.__h=[],n.__.some(function(e){e.__N&&(e.__=e.__N),e.u=e.__N=void 0})),F=t,P=0},B.diffed=function(e){se&&se(e);var t=e.__c;t&&t.__H&&(t.__H.__h.length&&at(ae.push(t)),t.__H.__.some(function(e){e.u&&(e.__H=e.u)})),F=null},B.__c=function(e,t){t.some(function(e){try{e.__h.some(U),e.__h=e.__h.filter(function(e){return!e.__||ot(e)})}catch(t){e.__h=[function(){throw t}]}}),ce&&ce(e,t)},B.unmount=function(e){le&&le(e);var t,n,r=e.__c;r&&r.__H&&(r.__H.__.some(function(r){try{if(r.__P&&r.__c){if(n===void 0){for(n=e.__;n&&(!n.__c||!n.__c.__P);)n=n.__;n&&=n.__c}r.__P=n,at(z.push(r))}else U(r)}catch(e){t=e}}),r.__H=void 0,t&&B.__e(t,r.__v))};var rt=typeof requestAnimationFrame==`function`;function it(e){var t=function(){clearTimeout(n),rt&&cancelAnimationFrame(r),setTimeout(e)},n=setTimeout(t,35),r=rt&&requestAnimationFrame(t)}function at(e){e!=1&&I==B.requestAnimationFrame||((I=B.requestAnimationFrame)||it)(nt)}function U(e){var t=e.__c;typeof t==`function`&&(e.__c=void 0,t())}function ot(e){e.__c=e.__()}function st(e,t){return!e||e.length!=t.length||t.some(function(t,n){return!L(t,e[n])})}function ct(e,t){return typeof t==`function`?t(e):t}var lt=function(e,t,n,r){var i;t[0]=0;for(var a=1;a<t.length;a++){var o=t[a++],s=t[a]?(t[0]|=o?1:2,n[t[a++]]):t[++a];o===3?r[0]=s:o===4?r[1]=Object.assign(r[1]||{},s):o===5?(r[1]=r[1]||{})[t[++a]]=s:o===6?r[1][t[++a]]+=s+``:o?(i=e.apply(s,lt(e,s,n,[``,null])),r.push(i),s[0]?t[0]|=2:(t[a-2]=0,t[a]=i)):r.push(s)}return r},ut=new Map,W=`mockpit-token`;function dt(){let e=location.hash.match(/token=([^&]+)/);return e&&(sessionStorage.setItem(W,decodeURIComponent(e[1])),history.replaceState(null,``,location.pathname+`#/routes`)),sessionStorage.getItem(W)}var en=class extends Error{constructor(e,t){super(t?.message||`HTTP ${e}`),this.status=e,this.code=t?.error}},tn=location.pathname.replace(/\/[^/]*$/,``)+`/api`;async function nn(e,t={}){let n=await fetch(tn+e,{method:t.method||`GET`,headers:{"X-Mockpit-Token":sessionStorage.getItem(W)||``,...t.body===void 0?{}:{"Content-Type":`application/json`}},body:t.body===void 0?void 0:JSON.stringify(t.body)});if(n.status===204)return null;let r=await n.json().catch(()=>null);if(!n.ok)throw new en(n.status,r);return r}var G=function(e){var t=ut.get(this);return t||(t=new Map,ut.set(this,t)),(t=lt(this,t.get(e)||(t.set(e,t=function(e){for(var t,n,r=1,i=``,a=``,o=[0],s=function(e){r===1&&(e||(i=i.replace(/^\s*\n\s*|\s*\n\s*$/g,``)))?o.push(0,e,i):r===3&&(e||i)?(o.push(3,e,i),r=2):r===2&&i===`...`&&e?o.push(4,e,0):r===2&&i&&!e?o.push(5,0,!0,i):r>=5&&((i||!e&&r===5)&&(o.push(r,0,i,n),r=6),e&&(o.push(r,e,0,n),r=6)),i=``},c=0;c<e.length;c++){c&&(r===1&&s(),s(c));for(var l=0;l<e[c].length;l++)t=e[c][l],r===1?t===`<`?(s(),o=[o],r=3):i+=t:r===4?i===`--`&&t===`>`?(r=1,i=``):i=t+i[0]:a?t===a?a=``:i+=t:t===`"`||t===`'`?a=t:t===`>`?(s(),r=1):r&&(t===`=`?(r=5,n=i,i=``):t===`/`&&(r<5||e[c][l+1]===`>`)?(s(),r===3&&(o=o[0]),r=o,(o=o[0]).push(2,0,r),r=0):t===` `||t===`	`||t===`
`||t===`\r`?(s(),r=2):i+=t),r===3&&i===`!--`&&(r=4,o=o[0])}return s(),o}(e)),t),arguments,[])).length>1?t:t[0]}.bind(function(e,t,n){var r,i,a,o={},s=arguments.length;for(a in t)a==`key`?r=t[a]:a==`ref`&&typeof e!=`function`?i=t[a]:o[a]=t[a];return s>2&&(o.children=s>3?h.call(arguments,2):n),v(e,o,r,i,null)}),rn=[`GET`,`POST`,`PUT`,`PATCH`,`DELETE`,`HEAD`,`OPTIONS`,`*`],an=[`json`,`text`,`html`,`xml`,`body`,`base64`,`file`,`redirect`,`none`],K=e=>e===void 0?void 0:JSON.parse(JSON.stringify(e)),on=()=>G`<svg class="mark" viewBox="0 0 32 32" aria-hidden="true">
  <rect width="32" height="32" rx="8" fill="#FF5B1F" />
  <path d="M9.64 23.36A9 9 0 1 1 22.36 23.36" fill="none" stroke="#17120E" stroke-width="2.6" stroke-linecap="round" />
  <path d="M16 17 20.6 11.6" stroke="#17120E" stroke-width="2.6" stroke-linecap="round" />
  <circle cx="16" cy="17" r="2.4" fill="#17120E" />
</svg>`,sn=({p:e=``})=>e.split(/(:[A-Za-z0-9_]+|\{[^}]+\}|\*\*?)/).map((e,t)=>t%2?G`<span class="param">${e}</span>`:e);function cn(){let[e,t]=V(location.hash||`#/routes`);return H(()=>{let e=()=>t(location.hash||`#/routes`);return addEventListener(`hashchange`,e),()=>removeEventListener(`hashchange`,e)},[]),e.slice(1).split(`/`).filter(Boolean)}var q=e=>location.hash=e;function J(e,t){for(let n of t){let t=e[n];(t==null||t===``||Array.isArray(t)&&!t.length||typeof t==`object`&&!Array.isArray(t)&&t&&!Object.keys(t).length||t===!1)&&delete e[n]}return e}function ln(e){for(let t of[`redirect`,`file`,`json`,`text`,`html`,`xml`,`body`,`base64`])if(e[t]!==void 0)return t;return`none`}function un(e){let t=[];return e.auth&&t.push(e.auth.type===`none`?`public`:`auth `+e.auth.type),e.validate&&t.push(`validate`),(e.delay||e.jitter)&&t.push(`delay ${e.delay||0}ms`),e.rateLimit&&t.push(`limit ${e.rateLimit.limit}/${e.rateLimit.window||`1m`}`),e.chaos&&t.push(`chaos`),e.disabled&&t.push(`disabled`),t}function dn(e){if(!e)return``;try{return JSON.stringify(JSON.parse(e),null,2)}catch{return e}}function Y({label:e,hint:t,children:n,wide:r}){return G`<label class=${`field`+(r?` wide`:``)}><span>${e}${t&&G` <small>${t}</small>`}</span>${n}</label>`}function X({value:e,onInput:t,placeholder:n,mono:r}){return G`<input class=${r?`mono`:``} value=${e??``} placeholder=${n} onInput=${e=>t(e.target.value)} />`}function Z({value:e,onInput:t,placeholder:n}){return G`<input type="number" value=${e??``} placeholder=${n}
    onInput=${e=>t(e.target.value===``?void 0:Number(e.target.value))} />`}function Q({value:e,options:t,onChange:n}){return G`<select value=${e} onChange=${e=>n(e.target.value)}>
    ${t.map(e=>G`<option value=${e}>${e}</option>`)}
  </select>`}function $({value:e,onChange:t,rows:n=6,allowEmpty:r=!0,onValid:i}){let[a,o]=V(e===void 0?``:JSON.stringify(e,null,2)),[s,c]=V(``),l=function(e){return R=5,et(function(){return{current:e}},[])}(e);H(()=>{JSON.stringify(e)!==JSON.stringify(l.current)&&(l.current=e,o(e===void 0?``:JSON.stringify(e,null,2)),c(``))},[e]);let u=e=>{if(o(e),e.trim()===``&&r)l.current=void 0,c(``),i?.(!0),t(void 0);else try{let n=JSON.parse(e);l.current=n,c(``),i?.(!0),t(n)}catch(e){c(e.message),i?.(!1)}};return G`<div class="jsonfield">
    <textarea class=${`mono`+(s?` bad`:``)} rows=${n} spellcheck="false" value=${a} onInput=${e=>u(e.target.value)} />
    ${s&&G`<div class="err">${s}</div>`}
  </div>`}function er({value:e={},onChange:t,keyLabel:n=`Name`,valueLabel:r=`Value`,multiline:i,newKey:a=`X-Header`}){let o=Object.entries(e||{}),s=(e,n,r)=>{let i=o.slice();i[e]=[n,r],t(Object.fromEntries(i))},c=e=>t(Object.fromEntries(o.filter((t,n)=>n!==e)));return G`<div class="pairs">
    ${o.map(([e,t],a)=>G`<div class="pair">
      <input class="mono" placeholder=${n} value=${e} onInput=${e=>s(a,e.target.value,t)} />
      ${i?G`<textarea class="mono" rows="3" placeholder=${r} value=${t} onInput=${t=>s(a,e,t.target.value)} />`:G`<input class="mono" placeholder=${r} value=${t} onInput=${t=>s(a,e,t.target.value)} />`}
      <button class="ghost" onClick=${()=>c(a)} title="Remove">✕</button>
    </div>`)}
    <button class="ghost small" onClick=${()=>{let n=o.length+1;for(;e&&a+n in e;)n++;t({...e,[a+n]:``})}}>+ Add</button>
  </div>`}function tr({ctx:e}){let[t,n]=V(``),r=[];e.docs.forEach(e=>(e.doc.routes||[]).forEach((t,n)=>r.push({d:e,r:t,i:n})));let i=r.filter(({r:e})=>!t||JSON.stringify([e.method,e.path,e.id,e.description]).toLowerCase().includes(t.toLowerCase()));return G`<section>
    <div class="bar">
      <h2>Routes <small>${r.length}</small></h2>
      <input class="search" placeholder="Filter…" value=${t} onInput=${e=>n(e.target.value)} />
      <button onClick=${()=>q(`#/routes/${e.docs[0].index}/new`)}>+ New route</button>
    </div>
    <p class="muted">Matched in this order: the first route whose method, path and conditions fit wins. Then resources, then ${e.info.proxy?`the proxy`:`404`}.</p>
    <table class="list">
      <thead><tr><th>Method</th><th>Path</th><th>Name</th><th>Responses</th><th>Controls</th>${e.docs.length>1&&G`<th>File</th>`}</tr></thead>
      <tbody>
        ${i.map(({d:t,r:n,i:r})=>G`<tr class=${n.disabled?`off`:``} onClick=${()=>q(`#/routes/${t.index}/${r}`)}>
          <td><span class=${`method m-`+(n.method||`GET`).toUpperCase().replace(`*`,`ANY`)}>${(n.method||`GET`).toUpperCase()}</span></td>
          <td class="mono">${e.info.basePath&&e.info.basePath!==`/`&&G`<span class="muted">${e.info.basePath}</span>`}<${sn} p=${n.path} /></td>
          <td>${n.id||``}${n.description&&G` <small class="muted">${n.description}</small>`}</td>
          <td>${(n.responses||[]).length}${n.strategy&&n.strategy!==`first`?G` <small class="muted">${n.strategy}</small>`:``}</td>
          <td>${un(n).map(e=>G`<span class="tag">${e}</span>`)}</td>
          ${e.docs.length>1&&G`<td class="muted">${t.name}</td>`}
        </tr>`)}
      </tbody>
    </table>
    ${!r.length&&G`<p class="empty">No routes yet.</p>`}
  </section>`}function nr({resp:e,strategy:t,templates:n,onChange:r,onRemove:i,onMove:a,setValid:o}){let s=ln(e),c=(t,n)=>r({...e,[t]:n});return G`<div class="card">
    <div class="card-head">
      <input class="title" placeholder="Response name" value=${e.name||``} onInput=${e=>c(`name`,e.target.value)} />
      <span class="spacer"></span>
      <button class="ghost small" onClick=${()=>a(-1)} title="Move up">↑</button>
      <button class="ghost small" onClick=${()=>a(1)} title="Move down">↓</button>
      <button class="ghost small danger" onClick=${i}>Remove</button>
    </div>
    <div class="grid">
      <${Y} label="Status"><${Z} value=${e.status} placeholder=${s===`redirect`?`302`:`200`} onInput=${e=>c(`status`,e)} /><//>
      <${Y} label="Body"><${Q} value=${s} options=${an} onChange=${t=>{let n={...e};for(let e of an)delete n[e];delete n.download,delete n.filename,t===`json`?n.json={}:t!==`none`&&(n[t]=``),r(n)}} /><//>
      <${Y} label="Content-Type" hint="optional"><${X} value=${e.contentType} onInput=${e=>c(`contentType`,e)} mono /><//>
      <${Y} label="Delay ms" hint="overrides route"><${Z} value=${e.delay} onInput=${e=>c(`delay`,e)} /><//>
      ${n.length>0&&G`<${Y} label="Use template"><${Q} value=${e.use||``} options=${[``,...n]} onChange=${e=>c(`use`,e)} /><//>`}
      ${t===`random`&&G`<${Y} label="Weight"><${Z} value=${e.weight} placeholder="1" onInput=${e=>c(`weight`,e)} /><//>`}
    </div>
    ${s===`json`&&G`<${Y} label="JSON body" hint="strings are templates; \"{{= expr }}\" inserts raw JSON" wide>
      <${$} value=${e.json} rows=${8} allowEmpty=${!1} onValid=${o} onChange=${e=>c(`json`,e)} /><//>`}
    ${[`text`,`html`,`xml`,`body`,`base64`].includes(s)&&G`<${Y} label=${s===`base64`?`Base64 body`:`Body`} hint=${s===`base64`?``:`a template: {{ .params.id }}, {{ name }}, {{ template "partial" . }}`} wide>
      <textarea class="mono" rows="6" value=${e[s]} onInput=${e=>c(s,e.target.value)} /><//>`}
    ${s===`file`&&G`<div class="grid">
      <${Y} label="File" hint="in the data folder; may be a template"><${X} value=${e.file} onInput=${e=>c(`file`,e)} mono /><//>
      <${Y} label="Download name" hint="sends it as an attachment"><${X} value=${e.filename} onInput=${e=>c(`filename`,e)} /><//>
      <label class="check"><input type="checkbox" checked=${!!e.download} onChange=${e=>c(`download`,e.target.checked)} /> Download</label>
    </div>`}
    ${s===`redirect`&&G`<${Y} label="Location" wide><${X} value=${e.redirect} onInput=${e=>c(`redirect`,e)} mono /><//>`}
    <details open=${!!(e.headers&&Object.keys(e.headers).length)}>
      <summary>Headers</summary>
      <${er} value=${e.headers} onChange=${e=>c(`headers`,e)} />
    </details>
    <details open=${!!e.when}>
      <summary>When <small class="muted">conditions, e.g. {"query": {"tab": "a"}, "body": {"user.role": "admin"}}</small></summary>
      <${$} value=${e.when} rows=${4} onValid=${o} onChange=${e=>c(`when`,e)} />
    </details>
    <details open=${!!e.cookies}>
      <summary>Cookies <small class="muted">[{"name": "sid", "value": "{{ uuid }}", "httpOnly": true}]</small></summary>
      <${$} value=${e.cookies} rows=${3} onValid=${o} onChange=${e=>c(`cookies`,e)} />
    </details>
  </div>`}var rr=[`match`,`validate`,`auth`,`rateLimit`,`chaos`];function ir({ctx:e,fileIndex:t,idx:n}){let r=e.docs.find(e=>e.index===Number(t)),i=n===`new`,a=r&&(i?{method:`GET`,path:`/new`,responses:[{json:{ok:!0}}]}:(r.doc.routes||[])[Number(n)]),[o,s]=V(()=>K(a)),[c,l]=V(`form`),[u,d]=V({});if(!r||!a)return G`<p class="empty">This route no longer exists. <a href="#/routes">Back to routes</a></p>`;let f=(e,t)=>s({...o,[e]:t}),p=e=>t=>d(n=>({...n,[e]:!t})),m=o.responses||[],h=(e,t)=>f(`responses`,m.map((n,r)=>r===e?t:n)),g=(e,t)=>{let n=e+t;if(n<0||n>=m.length)return;let r=m.slice();[r[e],r[n]]=[r[n],r[e]],f(`responses`,r)},_=e.docs.flatMap(e=>Object.keys(e.doc.templates||{})),v=Object.values(u).some(Boolean),y=async()=>{let t=J(K(o),[`id`,`description`,`strategy`,`disabled`,`delay`,`jitter`,...rr]);t.method===`GET`&&delete t.method,t.responses=(t.responses||[]).map(e=>J(e,[`name`,`status`,`contentType`,`delay`,`use`,`weight`,`headers`,`when`,`cookies`,`download`,`filename`])),t.responses.length||delete t.responses;let a=K(r.doc);a.routes=a.routes||[],i?a.routes.push(t):a.routes[Number(n)]=t,await e.save(r.index,a)&&q(`#/routes/${r.index}/${i?a.routes.length-1:n}`)},b=async()=>{if(!confirm(`Delete ${o.method||`GET`} ${o.path}?`))return;let t=K(r.doc);t.routes.splice(Number(n),1),t.routes.length||delete t.routes,await e.save(r.index,t)&&q(`#/routes`)},x=`curl -i -X ${(o.method||`GET`)===`*`?`GET`:o.method||`GET`} '${e.mockURL}${o.path.replace(/[:{]([A-Za-z0-9_]+)}?/g,`1`).replace(/\*\*?/g,`x`)}'`;return G`<section>
    <div class="bar">
      <a class="back" href="#/routes">← Routes</a>
      <h2>${i?`New route`:o.id||`${o.method||`GET`} ${o.path}`}</h2>
      <span class="spacer"></span>
      <div class="tabs"><button class=${c===`form`?`on`:``} onClick=${()=>l(`form`)}>Form</button><button class=${c===`json`?`on`:``} onClick=${()=>l(`json`)}>JSON</button></div>
    </div>
    ${i&&e.docs.length>1&&G`<${Y} label="Add to file"><${Q} value=${String(r.index)} options=${e.docs.map(e=>String(e.index))} onChange=${e=>q(`#/routes/${e}/new`)} /><//>`}
    ${c===`json`?G`<${$} value=${o} rows=${30} allowEmpty=${!1} onValid=${p(`json`)} onChange=${s} />`:G`
        <div class="grid route-grid">
          <${Y} label="Method"><${Q} value=${(o.method||`GET`).toUpperCase()} options=${rn} onChange=${e=>f(`method`,e)} /><//>
          <${Y} label="Path" hint=":id, {id}, *, **"><${X} value=${o.path} onInput=${e=>f(`path`,e)} mono /><//>
          <${Y} label="ID"><${X} value=${o.id} onInput=${e=>f(`id`,e)} mono /><//>
          <${Y} label="Strategy"><${Q} value=${o.strategy||`first`} options=${[`first`,`sequence`,`random`]} onChange=${e=>f(`strategy`,e===`first`?void 0:e)} /><//>
          <${Y} label="Delay ms"><${Z} value=${o.delay} onInput=${e=>f(`delay`,e)} /><//>
          <${Y} label="Jitter ms"><${Z} value=${o.jitter} onInput=${e=>f(`jitter`,e)} /><//>
        </div>
        <div class="grid desc-grid">
          <${Y} label="Description"><${X} value=${o.description} onInput=${e=>f(`description`,e)} /><//>
          <label class="check"><input type="checkbox" checked=${!!o.disabled} onChange=${e=>f(`disabled`,e.target.checked)} /> Disabled</label>
        </div>
        <h3>Responses <small class="muted">${o.strategy===`sequence`?`served in turn`:o.strategy===`random`?`picked at random by weight`:`the first whose conditions pass`}</small></h3>
        ${m.map((e,t)=>G`<${nr} key=${t} resp=${e} strategy=${o.strategy} templates=${_}
          setValid=${p(`r`+t)} onChange=${e=>h(t,e)} onRemove=${()=>f(`responses`,m.filter((e,n)=>n!==t))} onMove=${e=>g(t,e)} />`)}
        <button class="ghost" onClick=${()=>f(`responses`,[...m,{status:200,json:{}}])}>+ Add response</button>
        <h3>Controls <small class="muted">route-level; override the server's</small></h3>
        ${rr.map(e=>G`<details open=${!!o[e]}>
          <summary>${e} <small class="muted">${{match:`{"query": {"v": "2"}}`,validate:`{"body": {"type": "object", "required": ["name"]}}`,auth:`{"type": "bearer"} or {"type": "none"}`,rateLimit:`{"limit": 10, "window": "1m"}`,chaos:`{"errorRate": 0.2, "status": 503}`}[e]}</small></summary>
          <${$} value=${o[e]} rows=${4} onValid=${p(e)} onChange=${t=>f(e,t)} />
        </details>`)}`}
    <div class="actions">
      <button onClick=${y} disabled=${v||e.busy}>${e.busy?`Saving…`:`Save`}</button>
      ${!i&&G`<button class="ghost danger" onClick=${b}>Delete</button>`}
      <code class="curl" title="Try it">${x}</code>
    </div>
  </section>`}function ar({ctx:e}){return G`<section>
    <div class="bar"><h2>Templates & partials</h2></div>
    <p class="muted">Templates are named responses a route reuses with <code>"use"</code>. Partials are snippets used in any template as <code>{{ template "name" . }}</code>.</p>
    ${e.docs.map(t=>G`<${or} key=${t.index+t.hash} ctx=${e} d=${t} />`)}
  </section>`}function or({ctx:e,d:t}){let[n,r]=V(K(t.doc.templates)),[i,a]=V(K(t.doc.partials)||{}),[o,s]=V(!0);return G`<div class="card">
    ${e.docs.length>1&&G`<div class="card-head"><strong>${t.name}</strong></div>`}
    <h3>Templates <small class="muted">{"notFound": {"status": 404, "json": {"error": "not_found"}}}</small></h3>
    <${$} value=${n} rows=${12} onValid=${s} onChange=${r} />
    <h3>Partials</h3>
    <${er} value=${i} onChange=${a} keyLabel="name" valueLabel="template text" newKey="partial" multiline />
    <div class="actions"><button disabled=${!o||e.busy} onClick=${()=>{let r=K(t.doc);r.templates=n,r.partials=i,e.save(t.index,J(r,[`templates`,`partials`]))}}>Save</button></div>
  </div>`}function sr({ctx:e}){let t=[];e.docs.forEach(e=>(e.doc.resources||[]).forEach((n,r)=>t.push({d:e,r:n,i:r})));let n=()=>{let t=e.docs[0],n=K(t.doc);n.resources=[...n.resources||[],{name:`items`+((n.resources||[]).length||``),path:`/items`+((n.resources||[]).length||``),seed:[{id:1,name:`First`}]}],e.save(t.index,n)},r=async t=>{let n=await e.call(`/resources/reset${t?`?name=`+encodeURIComponent(t):``}`,{method:`POST`});n&&e.toast(`Reset ${n.reset} resource(s) to their seed`)};return G`<section>
    <div class="bar">
      <h2>Resources <small>${t.length}</small></h2>
      <span class="spacer"></span>
      <button class="ghost" onClick=${()=>r(``)}>Reset all data</button>
      <button onClick=${n}>+ New resource</button>
    </div>
    <p class="muted">Seeded collections with full CRUD, kept in memory. Lists take <code>?field=value</code>, <code>_like</code>/<code>_gte</code>/<code>_ne</code> suffixes, <code>q</code>, <code>_sort=-field</code>, <code>_page</code> and <code>_limit</code>.</p>
    ${t.map(({d:t,r:n,i})=>G`<${cr} key=${t.index+`:`+i+t.hash} ctx=${e} d=${t} r=${n} i=${i} onReset=${()=>r(n.name)} />`)}
  </section>`}function cr({ctx:e,d:t,r:n,i:r,onReset:i}){let[a,o]=V(K(n)),[s,c]=V(!0),l=(e,t)=>o({...a,[e]:t});return G`<div class="card">
    <div class="grid">
      <${Y} label="Name"><${X} value=${a.name} onInput=${e=>l(`name`,e)} mono /><//>
      <${Y} label="Path"><${X} value=${a.path} onInput=${e=>l(`path`,e)} mono /><//>
      <${Y} label="ID field"><${X} value=${a.idField} placeholder="id" onInput=${e=>l(`idField`,e)} mono /><//>
      <${Y} label="ID type"><${Q} value=${a.idType||``} options=${[``,`int`,`uuid`]} onChange=${e=>l(`idType`,e)} /><//>
      <${Y} label="Seed file" hint="JSON in the data folder"><${X} value=${a.seedFile} onInput=${e=>l(`seedFile`,e)} mono /><//>
      <label class="check"><input type="checkbox" checked=${!!a.envelope} onChange=${e=>l(`envelope`,e.target.checked)} /> {data, meta} envelope</label>
    </div>
    ${!a.seedFile&&G`<${Y} label="Seed" wide><${$} value=${a.seed} rows=${8} onValid=${c} onChange=${e=>l(`seed`,e)} /><//>`}
    <div class="actions">
      <button disabled=${!s||e.busy} onClick=${()=>{let n=K(t.doc);n.resources[r]=J(K(a),[`idField`,`idType`,`seed`,`seedFile`,`envelope`,`disabled`,`delay`,`jitter`,`auth`,`rateLimit`,`chaos`]),e.save(t.index,n)}}>Save</button>
      <button class="ghost" onClick=${i}>Reset data</button>
      <a class="button ghost" href=${e.mockURL+a.path} target="_blank" rel="noopener">Open ↗</a>
      <button class="ghost danger" onClick=${()=>{if(!confirm(`Delete resource ${n.name}?`))return;let i=K(t.doc);i.resources.splice(r,1),e.save(t.index,J(i,[`resources`]))}}>Delete</button>
    </div>
  </div>`}var lr={headers:`added to every response`,cors:`{"origins": ["http://localhost:3000"], "credentials": true}`,auth:`{"type": "bearer", "tokens": ["dev-token"]}`,rateLimit:`{"limit": 100, "window": "1m", "by": "ip"}`,chaos:`{"errorRate": 0.05, "timeoutRate": 0.01, "dropRate": 0.01}`,errors:`{"format": "problem"}`,proxy:`{"target": "https://api.example.com"}`,history:`{"keep": 5000, "maxBodyBytes": 65536}`,console:`{"path": "/__console"}`};function ur({ctx:e}){let t=e.docs.find(e=>e.hasServer)||e.docs[0],[n,r]=V(K(t.doc.server)||{}),[i,a]=V({}),o=(e,t)=>r({...n,[e]:t});return G`<section>
    <div class="bar"><h2>Server</h2>${e.docs.length>1&&G`<small class="muted">in ${t.name}</small>`}</div>
    <div class="grid">
      <${Y} label="Port" hint="restart to apply"><${Z} value=${n.port} placeholder="4010" onInput=${e=>o(`port`,e)} /><//>
      <${Y} label="Host" hint="restart to apply"><${X} value=${n.host} placeholder="127.0.0.1" onInput=${e=>o(`host`,e)} /><//>
      <${Y} label="Base path"><${X} value=${n.basePath} placeholder="/api" onInput=${e=>o(`basePath`,e)} mono /><//>
      <${Y} label="Data folder"><${X} value=${n.dataDir} placeholder=".mockpit/data" onInput=${e=>o(`dataDir`,e)} mono /><//>
      <${Y} label="Delay ms"><${Z} value=${n.delay} onInput=${e=>o(`delay`,e)} /><//>
      <${Y} label="Jitter ms"><${Z} value=${n.jitter} onInput=${e=>o(`jitter`,e)} /><//>
    </div>
    ${Object.entries(lr).map(([e,t])=>G`<details open=${!!n[e]}>
      <summary>${e} <small class="muted">${t}</small></summary>
      <${$} value=${n[e]} rows=${4} onValid=${t=>a(n=>({...n,[e]:!t}))} onChange=${t=>o(e,t)} />
    </details>`)}
    <div class="actions"><button disabled=${Object.values(i).some(Boolean)||e.busy} onClick=${()=>{let r=K(t.doc);r.server=J(K(n),[`port`,`host`,`basePath`,`dataDir`,`maxBodyBytes`,`delay`,`jitter`,...Object.keys(lr)]),e.save(t.index,J(r,[`server`]))}}>Save</button></div>
  </section>`}function dr({ctx:e,id:t}){let[n,r]=V({method:``,status:``,path:``,route:``}),[i,a]=V([]),[o,s]=V(!0),[c,l]=V(!1),u=e=>{let t=new URLSearchParams(Object.entries(n).filter(([,e])=>e));return e&&t.set(`before`,e),`/history?`+t},d=function(e,t){return R=8,et(function(){return e},t)}(async()=>{let t=await e.call(u());t&&(a(t),l(t.length===100))},[n]);H(()=>{d()},[d]),H(()=>{if(!o)return;let e=setInterval(d,2e3);return()=>clearInterval(e)},[o,d]);let f=async()=>{let t=await e.call(u(i[i.length-1].id));t&&(a([...i,...t]),l(t.length===100))},p=async()=>{confirm(`Delete all request history?`)&&(await e.call(`/history`,{method:`DELETE`}),d())},m=e=>t=>r({...n,[e]:t});return e.info.history?G`<section class=${t?`split`:``}>
    <div>
      <div class="bar">
        <h2>History</h2>
        <span class="spacer"></span>
        <label class="check"><input type="checkbox" checked=${o} onChange=${e=>s(e.target.checked)} /> Live</label>
        <button class="ghost danger" onClick=${p}>Clear</button>
      </div>
      <div class="filters">
        <${Q} value=${n.method} options=${[``,...rn.slice(0,-1)]} onChange=${m(`method`)} />
        <input placeholder="Status (404, 4xx)" value=${n.status} onInput=${e=>m(`status`)(e.target.value)} />
        <input placeholder="Path contains" value=${n.path} onInput=${e=>m(`path`)(e.target.value)} />
        <input placeholder="Route" value=${n.route} onInput=${e=>m(`route`)(e.target.value)} />
      </div>
      <table class="list">
        <thead><tr><th>Time</th><th>Method</th><th>Path</th><th>Status</th><th>Served by</th><th>ms</th></tr></thead>
        <tbody>${i.map(e=>G`<tr class=${String(e.id)===t?`sel`:``} onClick=${()=>q(`#/history/`+e.id)}>
          <td class="muted mono">${new Date(e.time).toLocaleTimeString()}</td>
          <td><span class=${`method m-`+e.method}>${e.method}</span></td>
          <td class="mono">${e.path}${e.query?`?`+e.query:``}</td>
          <td><span class=${`status s`+String(e.status)[0]}>${e.status}</span></td>
          <td class="nowrap">${e.route||e.kind}${e.response?G` <small class="muted">› ${e.response}</small>`:``}</td>
          <td class="muted mono">${e.durationMs.toFixed(1)}</td>
        </tr>`)}</tbody>
      </table>
      ${!i.length&&G`<p class="empty">No requests yet. Call the mock API at <code>${e.mockURL}</code>.</p>`}
      ${c&&G`<button class="ghost" onClick=${f}>Older…</button>`}
    </div>
    ${t&&G`<${ni} ctx=${e} id=${t} />`}
  </section>`:G`<section><h2>History</h2><p class="empty">History is off (server.history.enabled: false, or --no-history).</p></section>`}function ei({headers:e}){return G`<table class="kv">${Object.entries(e||{}).sort().map(([e,t])=>G`<tr><td>${e}</td><td class="mono">${t.join(`, `)}</td></tr>`)}</table>`}function ti({text:e,b64:t,size:n,truncated:r}){return t?G`<p class="muted">${n} bytes of binary data${r?` (cut)`:``}</p>`:e?G`<pre>${dn(e)}</pre>${r&&G`<p class="muted">Cut to the first ${e.length} of ${n} bytes</p>`}`:G`<p class="muted">No body</p>`}function ni({ctx:e,id:t}){let[n,r]=V(null);return H(()=>{r(null),e.call(`/history/`+t).then(r)},[t]),n?G`<aside class="detail">
    <div class="bar"><h3><span class=${`method m-`+n.method}>${n.method}</span> <span class="mono">${n.path}${n.query?`?`+n.query:``}</span></h3><span class="spacer"></span><a href="#/history">✕</a></div>
    <p class="muted">${new Date(n.time).toLocaleString()} · ${n.remoteIp} · ${n.durationMs.toFixed(1)} ms · ${n.route||n.kind}${n.response?` › `+n.response:``}</p>
    <h4>Request headers</h4><${ei} headers=${n.requestHeaders} />
    <h4>Request body</h4><${ti} text=${n.requestBody} b64=${n.requestBodyBase64} size=${n.requestSize} truncated=${n.requestTruncated} />
    <h4>Response <span class=${`status s`+String(n.status)[0]}>${n.status}</span></h4><${ei} headers=${n.responseHeaders} />
    <h4>Response body</h4><${ti} text=${n.responseBody} b64=${n.responseBodyBase64} size=${n.responseSize} truncated=${n.responseTruncated} />
  </aside>`:G`<aside class="detail"><p class="muted">Loading…</p></aside>`}function ri({onToken:e}){let[t,n]=V(``);return G`<div class="center"><div class="lock">
    <${on} />
    <h1>mockpit console</h1>
    <p>Open the console link that <code>mockpit run</code> printed in your terminal, or paste its token.</p>
    <form onSubmit=${n=>{n.preventDefault(),t.trim()&&(function(e){sessionStorage.setItem(W,e.trim())}(t),e())}}>
      <input class="mono" placeholder="token" autofocus value=${t} onInput=${e=>n(e.target.value)} />
      <button type="submit">Open</button>
    </form>
  </div></div>`}dt(),function(t,n){var r,i,a,o;e.__&&e.__(t,n),n.nodeType==9&&(n=n.documentElement),i=(r=t&&32&t.__u)?null:n.__k,n.__k=v(y,{children:[t]}),a=[],o=[],A(n,n.__k,i||d,d,n.namespaceURI,i?null:n.firstChild?h.call(n.childNodes):null,a,i?i.__e:n.firstChild,r,o),M(a,n.__k,o),n.__k.props.children=null}(G`<${function(){let e=cn(),[t,n]=V(dt()),[r,i]=V(null),[a,o]=V([]),[s,c]=V(``),[l,u]=V(``),[d,f]=V(!1),p=async(e,t)=>{try{return await nn(e,t)}catch(e){return e.status===401&&n(null),c(e.message),null}},m=async()=>{let e=await p(`/info`);if(!e)return;let t=await Promise.all(e.files.map(e=>p(`/files/`+e.index)));t.some(e=>!e)||(i(e),o(t.map((t,n)=>({...t,...e.files[n],hash:t.hash}))))};if(H(()=>{t&&m()},[t]),H(()=>{if(l){let e=setTimeout(()=>u(``),2500);return()=>clearTimeout(e)}},[l]),!t)return G`<${ri} onToken=${()=>n(dt())} />`;if(!r)return G`<div class="center"><div class="lock"><${on} />${s?G`<p class="err">${s}</p>`:G`<p class="muted">Connecting…</p>`}</div></div>`;let h={info:r,docs:a,busy:d,call:p,toast:u,mockURL:`${location.protocol}//${location.host}${r.basePath}`,save:async(e,t)=>{let n=a.find(t=>t.index===e);f(!0),c(``);try{return await nn(`/files/`+e,{method:`PUT`,body:{hash:n.hash,doc:t}}),await m(),u(`Saved ${n.name}: serving it now`),!0}catch(e){return c(e.message),e.status===409&&await m(),!1}finally{f(!1)}}},[g,_,v]=e;return G`<div class="app">
    <header>
      <a class="brand" href="#/routes"><${on} />mockpit</a>
      <nav>${[[`routes`,`Routes`],[`templates`,`Templates`],[`resources`,`Resources`],[`server`,`Server`],[`history`,`History`]].map(([e,t])=>G`<a class=${g===e?`on`:``} href=${`#/`+e}>${t}</a>`)}</nav>
      <span class="spacer"></span>
      <div class="status-line">
        <span class="meta">${r.endpoints.length} endpoints · ${a.map(e=>e.name).join(`, `)} · v${r.version.replace(/^v/,``)}</span>
        <a class="live" href=${h.mockURL||`/`} target="_blank" rel="noopener" title="Serving the mock API here"><i class="dot"></i>${h.mockURL||`/`}</a>
        <button class="ghost icon" title="Reload files" aria-label="Reload files" onClick=${m}>↻</button>
      </div>
    </header>
    ${s&&G`<div class="banner err" onClick=${()=>c(``)}><pre>${s}</pre><span>✕</span></div>`}
    ${l&&G`<div class="toast">${l}</div>`}
    <main>
      ${g===`routes`&&!_&&G`<${tr} ctx=${h} />`}
      ${g===`routes`&&_&&G`<${ir} key=${_+`/`+v+a.map(e=>e.hash).join()} ctx=${h} fileIndex=${_} idx=${v} />`}
      ${g===`templates`&&G`<${ar} ctx=${h} />`}
      ${g===`resources`&&G`<${sr} ctx=${h} />`}
      ${g===`server`&&G`<${ur} key=${a.map(e=>e.hash).join()} ctx=${h} />`}
      ${g===`history`&&G`<${dr} ctx=${h} id=${_} />`}
    </main>
  </div>`}} />`,document.getElementById(`app`));