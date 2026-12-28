// Builds the console in another language: the same source with that
// language's words in it (words.ts), as files of its own. So nobody loads a
// dictionary, English stays as it was, and what people and apps wrote never
// goes through it.
import { existsSync } from "node:fs";
import type { Plugin } from "vite";
import { commonFile, enums, ownModule, said, textFile, wordsFile } from "./files.ts";

/** Both languages in one build, for a console in which one switches: when says as it runs whether it is lang. */
export function alsoIn(lang: string, when: string): Plugin {
  const api = enums();
  return {
    name: "words",
    enforce: "pre",
    transform(code, id) {
      const file = textFile(id);
      if (!file) return null;
      for (const f of [wordsFile(lang, file), commonFile(lang)]) if (existsSync(f)) this.addWatchFile(f);
      return { code: said(lang, file, code, api, when).code, map: null };
    },
  };
}

export function inLanguage(lang: string): Plugin {
  const api = enums();
  return {
    name: "words",
    enforce: "pre",
    async resolveId(source, importer, options) {
      if (!importer || !/^\.{1,2}\//.test(source)) return null;
      const to = await this.resolve(source, importer, { ...options, skipSelf: true });
      const file = to && textFile(to.id);
      const own = file && ownModule(lang, file);
      return own && own !== importer ? own : null;
    },
    transform(code, id) {
      const file = textFile(id);
      if (!file) return null;
      for (const f of [wordsFile(lang, file), commonFile(lang)]) if (existsSync(f)) this.addWatchFile(f);
      return { code: said(lang, file, code, api).code, map: null };
    },
    transformIndexHtml: (html) => html.replace('<html lang="en">', `<html lang="${lang}">`),
    // Beside the English page. Every other file is named by what is in it.
    generateBundle: {
      order: "post",
      handler(_, bundle) {
        const page = bundle["index.html"];
        if (page?.type !== "asset") return;
        delete bundle["index.html"];
        this.emitFile({ type: "asset", fileName: `index.${lang}.html`, source: page.source });
      },
    },
  };
}
