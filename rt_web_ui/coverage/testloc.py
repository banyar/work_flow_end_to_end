# Finds where each function a coverage entry names lives, so the pages never
# show a stale file:line after a test file is edited or a test is moved.
import os, re, subprocess
RT = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', '..'))
REPOS = [('noc_automation', 'NocAutomationCodeMerge/noc_automation'),
         ('rtutil', 'NocAutomationCodeMerge/remote-resolved-queue-transfer'),
         ('rtdatacore', 'rtdatacore'), ('pipeline_report', 'pipeline_report')]
_index = None


def index():
    """name -> [(repo, file relative to RT, line)] for every func in *_test.go."""
    global _index
    if _index is None:
        _index = {}
        for repo, path in REPOS:
            out = subprocess.run(['grep', '-rn', '--include=*_test.go', '-E', r'^func \w+\(', os.path.join(RT, path)],
                                 capture_output=True, text=True).stdout
            for line in out.splitlines():
                f, ln, rest = line.split(':', 2)
                if '/vendor/' in f:
                    continue
                name = re.match(r'func (\w+)\(', rest).group(1)
                _index.setdefault(name, []).append((repo, os.path.relpath(f, RT), int(ln)))
    return _index


def locate(test):
    """Fills test['repo'], ['file'] and ['line'] from the source. A name like
    "TestX/sub case" is found by TestX. Raises LookupError when the function
    is gone or the name is ambiguous across files."""
    top = re.split(r'[/ ]', test['name'], 1)[0]
    hits = index().get(top, [])
    same_repo = [h for h in hits if h[0] == test.get('repo')] or hits
    if len(same_repo) > 1:
        same_file = [h for h in same_repo if os.path.basename(h[1]) == os.path.basename(test.get('file', ''))]
        same_repo = same_file or same_repo
    if len(same_repo) != 1:
        raise LookupError(f"{test['name']}: {'not found' if not hits else 'found in ' + str(same_repo)}")
    test['repo'], test['file'], test['line'] = same_repo[0]
    return test


def locate_code(fn):
    """Fills fn['line'] for a code location from the source, like locate does
    for tests: a .go entry by its func name ("Recv.Name" or "Name", anything
    after a space is a note), any other file by its 'anchor' text. Entries with
    neither keep their line. Raises LookupError when the code is gone."""
    path = os.path.join(RT, fn['file'])
    if not os.path.exists(path):
        raise LookupError(f"{fn['name']}: {fn['file']} does not exist")
    lines = open(path, encoding='utf-8', errors='replace').read().split('\n')
    if fn.get('anchor'):
        hits = [n + 1 for n, l in enumerate(lines) if fn['anchor'] in l]
    elif fn['file'].endswith('.go'):
        ref = fn['name'].split(' ', 1)[0]
        recv, _, name = ref.rpartition('.')
        pat = re.compile(r'^func\s+(\([^)]*\b' + re.escape(recv) + r'\)\s*)?' + re.escape(name) + r'\b' if recv
                         else r'^func\s+(\([^)]*\)\s*)?' + re.escape(name) + r'\b')
        hits = [n + 1 for n, l in enumerate(lines) if pat.match(l)]
        if not hits:  # a var, const or type rather than a func
            pat = re.compile(r'^\s*(var|const|type)?\s*' + re.escape(name) + r'\b')
            hits = [n + 1 for n, l in enumerate(lines) if pat.match(l)]
    else:
        return fn
    if len(hits) != 1:
        raise LookupError(f"{fn['name']} in {fn['file']}: {'not found' if not hits else 'found at lines ' + str(hits)}")
    fn['line'] = hits[0]
    return fn
