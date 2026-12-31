import assert from 'node:assert/strict'
import { readdirSync,readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import {parse,compileTemplate} from 'vue/compiler-sfc'

// vue-tsc can accept multi-statement event handlers that fail Vite's actual
// template parser after formatting. Exercise the same compiler before deploy.
test('support templates compile with the production Vue compiler',()=>{
 const dir=new URL('./',import.meta.url)
 const files=readdirSync(dir).filter(name=>name.endsWith('.vue'))
 assert.ok(files.length>0)
 for(const file of files){
  const path=new URL(file,dir)
  const filename=fileURLToPath(path)
  const {descriptor,errors}=parse(readFileSync(path,'utf8'),{filename})
  assert.deepEqual(errors,[],file)
  const built=compileTemplate({source:descriptor.template.content,filename,id:'support-check',compilerOptions:{expressionPlugins:['typescript']}})
  assert.deepEqual(built.errors,[],file)
 }
})
