export default {
  executablePath: options => {
    if (options.browser !== 'chrome' || options.headless !== 'shell') throw Error('wrong browser mode');
    return process.execPath;
  },
  defaultArgs: options => {
    if (options.browser !== 'chrome' || options.headless !== 'shell' || !options.userDataDir) throw Error('wrong browser arguments');
    return [];
  },
  connect: async () => ({on: () => {}, close: async () => {}}),
};
