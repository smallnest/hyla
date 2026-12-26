const assert = require('node:assert/strict');
const script = require('node:fs').readFileSync(require.resolve('../universe.js'), 'utf8');
const handlers = {}, sent = [], routes = [];
const parent = {postMessage: msg => sent.push(msg)};
const field = {id:'field', type:'text', value:'demo', matches:()=>true, closest:()=>null};
const location = {origin:'http://localhost:1234', pathname:'/', search:'', hash:'', assign:path=>routes.push(path)};
new Function('window','parent','controller','history','addEventListener','location','document',script)(
  {}, parent, 'controller', {}, (name,fn)=>handlers[name]=fn, location, {getElementById:()=>field});
const receive = data => handlers.message({source:parent,origin:'controller',data});
receive({type:'hyla-lead',enabled:true});
assert.equal(sent.pop().path, '/');
const input = () => handlers.input({isTrusted:true,target:field});
input();
assert.equal(sent.pop().state.value,'demo');
sent.length = 0;
for (const type of ['password','hidden','file']) {
  field.type = type;
  input();
  receive({type:'hyla-field',key:'id:field',state:{value:'overwrite'}});
  assert.equal(field.value,'demo');
}
field.type = 'text';
field.autocomplete = 'billing cc-number';
input();
assert.equal(sent.length,0);
for (const path of ['//example.invalid','/\\example.invalid','javascript:alert(1)','/ok?q=1']) {
  receive({type:'hyla-nav',path});
}
assert.deepEqual(routes,[location.origin+'/ok?q=1']);
