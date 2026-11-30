#!/usr/bin/env node
// 让设置里的「打开配置文件」按钮在容器里也能用。
//
// 背景：dsh 这个按钮走的是服务器端 `xdg-open`（要本机有桌面/编辑器），容器里必然
// `spawn xdg-open ENOENT`。网关已经提供只读、密钥打码的 /config 页面，这里把按钮
// 改成直接打开那个页面。
//
// 只在镜像构建时对**干净的 npm 包**做一次字符串替换：
//   - 目标串不存在（dsh 改了实现）→ 直接失败，让 CI 变红，绝不静默带病构建
//   - 已经是替换后的形态 → 跳过，重复执行安全
import { readFileSync, writeFileSync, existsSync } from "node:fs";

const FILE = "/opt/node/lib/node_modules/@deepseek-ai/dsh/node_modules/@deepseek-ai/dsh-client-ui-settings-general/lib/client.js";
const FROM = "const result=await this.ctx.remote.settings.openSettingsDocument();if(!result.ok){const{message}=result.error;this.store.update(state=>{state.error=message})}";
const TO = 'globalThis.open("/config","_blank")';

if (!existsSync(FILE)) {
  console.error(`[patch-settings-document] 找不到 ${FILE}（dsh 的包结构变了？）`);
  process.exit(1);
}

const source = readFileSync(FILE, "utf8");

if (source.includes(TO)) {
  console.log("[patch-settings-document] 已经是补丁后的形态，跳过");
  process.exit(0);
}

const hits = source.split(FROM).length - 1;
if (hits !== 1) {
  console.error(`[patch-settings-document] 目标串命中 ${hits} 次（期望 1 次），dsh 可能改了实现，拒绝打补丁`);
  process.exit(1);
}

const patched = source.replace(FROM, TO);
writeFileSync(FILE, patched);
console.log("[patch-settings-document] 已把「打开配置文件」按钮改为打开 /config");
