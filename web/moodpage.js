/* Thistle's Moods page thinks it's inside the browser. This passes what it asks to the mail window around it. (MIT) */
'use strict';
globalThis.browser = { runtime: { sendMessage: m => parent.Moods.ask(m) }, storage: parent.browser.storage, tabs: { create: ({ url }) => parent.App.outside(url) } };
