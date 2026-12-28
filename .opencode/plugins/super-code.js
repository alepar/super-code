/**
 * super-code plugin for OpenCode.ai
 *
 * Auto-registers the bundled skills/ directory via config hook and exports each
 * shell command's session (plus parent session for task subagents) so the
 * workflow engine can distinguish a child from its coordinator.
 */

import path from 'path';
import { fileURLToPath } from 'url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));

export const SuperCodePlugin = async ({ client }) => {
  const skillsDir = path.resolve(__dirname, '../../skills');

  // A session's parent never changes: look each one up once. A failed lookup
  // is not cached, so a later command can verify it.
  const parents = new Map();
  const parentOf = async (sessionID) => {
    if (parents.has(sessionID)) return parents.get(sessionID);
    try {
      const res = await client.session.get({ path: { id: sessionID } });
      if (!res?.data) return 'unknown';
      const parent = res.data.parentID || '';
      parents.set(sessionID, parent);
      return parent;
    } catch {
      return 'unknown';
    }
  };

  return {
    // Export the calling session and its parent session so the workflow engine
    // can tell a child from its coordinator. Both variables are always set to
    // avoid inheriting outer OpenCode session variables.
    'shell.env': async (input, output) => {
      if (!input?.sessionID) return;
      output.env.OPENCODE_SESSION_ID = input.sessionID;
      output.env.OPENCODE_PARENT_SESSION_ID = await parentOf(input.sessionID);
    },

    // Register bundled skills/ path into live config without manual symlinks.
    config: async (config) => {
      config.skills = config.skills || {};
      config.skills.paths = config.skills.paths || [];
      if (!config.skills.paths.includes(skillsDir)) {
        config.skills.paths.push(skillsDir);
      }
    }
  };
};

export default SuperCodePlugin;
