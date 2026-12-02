// A double of the installed Mermaid CLI. The test writes fixture.json beside it
// with the stage log path, the startup delay and the PNG to return.
import {appendFileSync, readFileSync} from 'node:fs';

const fixture = JSON.parse(readFileSync(new URL('./fixture.json', import.meta.url), 'utf8'));
const stage = name => appendFileSync(fixture.stages, JSON.stringify({pid: process.pid, stage: name, time: Date.now()}) + '\n');
globalThis.backendStage = stage;
stage('module loaded');
await new Promise(resolve => setTimeout(resolve, fixture.startupDelay));

const ready = async (url, value) => {
  const response = await fetch(url + '?ready=' + encodeURIComponent(value));
  if (!response.ok) throw Error('readiness delivery failed');
  stage('ready');
};
process.on('exit', () => stage('launcher exit'));

export async function renderMermaid(browser, source) {
  stage('render entered');
  if (source.startsWith('wait:')) {
    await ready(source.slice(5), 'ready');
    await new Promise(() => { setInterval(() => {}, 1000); });
  }
  if (source.startsWith('spin:')) {
    process.on('SIGINT', () => {});
    await ready(source.slice(5), String(globalThis.browserPID));
    while (true) {}
  }
  if (source === 'control') throw Error('untrusted\x1b]52;foo\x07\u009b2J');
  if (source === 'fail') throw Error('intentional backend diagnostic');
  return {data: Buffer.from(fixture.png, 'base64')};
}
