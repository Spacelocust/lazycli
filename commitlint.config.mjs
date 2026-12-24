// Commit message rules for the CI "Commit messages" job
// (wagoid/commitlint-github-action@v6). The action reads this file from the
// runner workspace, so the job checks the repo out first; without the file it
// falls back to plain config-conventional. The file must be an ES module:
// the action rejects `.js` config files.
//
// Extends the config-conventional preset packed into the action, with
// body-max-line-length disabled by repo-owner decision: long explanatory body
// lines are allowed. Every other config-conventional rule (type enum, header
// max length, subject rules, and so on) stays enforced.
export default {
  extends: ['@commitlint/config-conventional'],
  rules: {
    'body-max-line-length': [0, 'always', 100],
  },
};
