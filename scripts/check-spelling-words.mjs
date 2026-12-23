import { glob, readFile } from "node:fs/promises";

// cspell does not report the words of its dictionary that no file uses any longer.
const config = JSON.parse(await readFile(new URL("../cspell.json", import.meta.url), "utf8"));
const root = new URL("..", import.meta.url);
let corpus = "";
for await (const file of glob(config.files, { cwd: root, exclude: config.ignorePaths })) {
  corpus += (await readFile(new URL(file, root), "utf8")).toLowerCase() + "\n";
}
for (const word of config.words) {
  if (!corpus.includes(word.toLowerCase())) {
    console.error(`cspell.json: no checked file uses "${word}"`);
    process.exitCode = 1;
  }
}
