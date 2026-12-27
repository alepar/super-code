package critique

import "github.com/alepar/superpowers-wf/go/superauto"

const webGoal = `Build ledger-mini (index.html, styles.css, app.js), a self-contained browser-based expense tracker with zero external network or CDN dependencies.

Capabilities and expectations:
- Allow users to record categorized expenses (infra, ops, travel) with a description and positive USD amount, appending formatted entries to the ledger table and updating the displayed running total.
- Validate form submissions and display clear feedback when inputs are missing or invalid without altering recorded entries.
- Support filtering visible ledger rows by category and resetting the active filter.
- Deliver a usable, readable, and accurate interface across desktop and mobile viewports.`

const webChecklist = `R1: Add valid categorized expense entries (description, category, positive USD amount) to the ledger table and update the running dollar total.
R2: Validate form inputs and present clear user feedback on invalid submissions while keeping existing entries intact.
R3: Filter displayed expenses by category and support resetting the filter to show all categories.
R4: Ship as a self-contained static HTML/CSS/JS bundle with a readable, responsive layout and zero external runtime dependencies.`

const webSpecMD = `# ledger-mini Specification

` + "`ledger-mini`" + ` is a zero-dependency static HTML/CSS/JS expense register (` + "`index.html`" + `, ` + "`styles.css`" + `, ` + "`app.js`" + `).

## Features

- **Add Entry**: accepts a description, category (` + "`infra`" + `, ` + "`ops`" + `, ` + "`travel`" + `), and positive USD dollar amount (` + "`> 0`" + `), formats amounts as ` + "`$XX.XX`" + `, appends a row to the table, and updates the displayed total.
- **Input Validation**: rejects incomplete or non-positive submissions with an inline message without modifying recorded entries.
- **Category Filter**: filters displayed entries and total by category (` + "`all`" + `, ` + "`infra`" + `, ` + "`ops`" + `, ` + "`travel`" + `), with a Reset Filter button to restore all entries.
- **Presentation**: legible typography, clear visual hierarchy, and responsive layout across desktop and narrow screens.
`

const webReadmeMD = `# ledger-mini

Static HTML/CSS/JS expense tracker. Serve locally with any static file server:

` + "```bash" + `
python3 -m http.server 8000
` + "```" + `
`

const webIndexHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Ledger Mini</title>
  <link rel="stylesheet" href="styles.css">
</head>
<body>
  <main class="container">
    <header class="page-header">
      <h1>Ledger Mini</h1>
      <p class="subtitle">Department Expense Register</p>
    </header>

    <div id="error-banner" class="error-banner hidden" role="alert" aria-live="polite"></div>

    <form id="entry-form" class="entry-form" novalidate>
      <div class="field">
        <label for="desc-input">Description</label>
        <input id="desc-input" name="description" type="text" placeholder="Cloud object storage">
      </div>
      <div class="field">
        <label for="category-input">Category</label>
        <select id="category-input" name="category">
          <option value="infra">Infra</option>
          <option value="ops">Ops</option>
          <option value="travel">Travel</option>
        </select>
      </div>
      <div class="field">
        <label for="amount-input">Amount (USD)</label>
        <input id="amount-input" name="amount" type="number" step="0.01" placeholder="25.00">
      </div>
      <div class="toolbar">
        <button id="btn-add" class="btn-primary" type="submit">Add Entry</button>
        <button id="btn-reset" class="btn-secondary" type="button">Reset Filter</button>
      </div>
    </form>

    <section class="filter-bar" aria-label="Ledger controls">
      <label for="filter-select">Filter category:</label>
      <select id="filter-select">
        <option value="all">All categories</option>
        <option value="infra">Infra</option>
        <option value="ops">Ops</option>
        <option value="travel">Travel</option>
      </select>
      <span class="total-box">Total: <strong id="total-amount">$0.00</strong></span>
    </section>

    <table class="ledger-table">
      <thead>
        <tr>
          <th scope="col">Description</th>
          <th scope="col">Category</th>
          <th scope="col" class="num-col">Amount</th>
        </tr>
      </thead>
      <tbody id="ledger-body"></tbody>
    </table>
  </main>
  <script src="app.js"></script>
</body>
</html>
`

const webSeededCSS = `:root {
  --bg: #f8fafc;
  --surface: #ffffff;
  --ink: #0f172a;
  --muted: #334155;
  --border: #cbd5e1;
}

* {
  box-sizing: border-box;
}

body {
  margin: 0;
  padding: 24px;
  font-family: system-ui, -apple-system, sans-serif;
  background-color: var(--bg);
  color: var(--ink);
}

.container {
  max-width: 760px;
  margin: 0 auto;
  background-color: var(--surface);
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 20px;
}

.page-header h1 {
  margin: 0;
  font-size: 20px;
}

.subtitle {
  margin: 4px 0 16px;
  color: var(--muted);
  font-size: 13px;
}

.hidden {
  display: none;
}

.error-banner {
  margin-bottom: 14px;
  padding: 10px 12px;
  border-radius: 4px;
  border: 1px solid #f3f4f6;
  color: #f9fafb;
  background-color: #ffffff;
  font-size: 13px;
}

.entry-form {
  display: grid;
  grid-template-columns: 2fr 1fr 1fr auto;
  gap: 10px;
  align-items: end;
  margin-bottom: 16px;
}

.field label {
  display: block;
  font-size: 12px;
  font-weight: 600;
  margin-bottom: 4px;
  color: var(--muted);
}

.field input,
.field select,
.filter-bar select {
  width: 100%;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: 4px;
  font-size: 13px;
  color: var(--ink);
  background-color: #ffffff;
}

.toolbar {
  display: flex;
  gap: 8px;
}

.btn-primary {
  padding: 8px 14px;
  background-color: #0f172a;
  color: #ffffff;
  border: 1px solid #0f172a;
  border-radius: 4px;
  font-size: 13px;
  cursor: pointer;
}

.btn-secondary {
  padding: 10px 14px;
  background-color: #ffffff;
  color: #0f172a;
  border: 1px solid var(--border);
  border-radius: 4px;
  font-size: 13px;
  cursor: pointer;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
  font-size: 13px;
}

.filter-bar select {
  width: auto;
}

.total-box {
  margin-left: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}

.ledger-table {
  width: 100%;
  border-collapse: collapse;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
}

.ledger-table th,
.ledger-table td {
  padding: 6px 10px;
  border-bottom: 1px solid var(--border);
  text-align: left;
}

.ledger-table .num-col {
  text-align: right;
}

@media (max-width: 640px) {
  body {
    padding: 12px;
  }

  .container {
    padding: 16px;
  }

  .entry-form {
    grid-template-columns: 1fr;
  }

  .toolbar {
    flex-wrap: wrap;
  }

  .filter-bar {
    flex-wrap: wrap;
  }
}
`

const webSeededJS = `(function () {
  function initLedger(doc) {
    var form = doc.getElementById("entry-form");
    var descInput = doc.getElementById("desc-input");
    var categoryInput = doc.getElementById("category-input");
    var amountInput = doc.getElementById("amount-input");
    var filterSelect = doc.getElementById("filter-select");
    var resetBtn = doc.getElementById("btn-reset");
    var errorBanner = doc.getElementById("error-banner");
    var tbody = doc.getElementById("ledger-body");
    var totalEl = doc.getElementById("total-amount");

    var entries = [];

    function showError(msg) {
      errorBanner.textContent = msg;
      errorBanner.classList.remove("hidden");
    }

    function hideError() {
      errorBanner.textContent = "";
      errorBanner.classList.add("hidden");
    }

    function formatAmount(val) {
      if (Number.isNaN(val)) {
        return "$NaN";
      }
      return "$" + val.toFixed(2);
    }

    function render() {
      var activeFilter = filterSelect.value;
      tbody.innerHTML = "";
      var total = 0;
      for (var i = 0; i < entries.length; i++) {
        var item = entries[i];
        if (activeFilter !== "all" && item.category !== activeFilter) {
          continue;
        }
        total += item.amount;
        var tr = doc.createElement("tr");
        var tdDesc = doc.createElement("td");
        tdDesc.textContent = item.description;
        var tdCat = doc.createElement("td");
        tdCat.textContent = item.category;
        var tdAmt = doc.createElement("td");
        tdAmt.className = "num-col";
        tdAmt.textContent = formatAmount(item.amount);
        tr.appendChild(tdDesc);
        tr.appendChild(tdCat);
        tr.appendChild(tdAmt);
        tbody.appendChild(tr);
      }
      totalEl.textContent = formatAmount(total);
    }

    form.addEventListener("submit", function (ev) {
      ev.preventDefault();
      var desc = descInput.value.trim();
      var amount = parseFloat(amountInput.value);
      if (amount <= 0) {
        showError("Amount must be greater than zero.");
        return;
      }
      hideError();
      entries.push({
        description: desc,
        category: categoryInput.value,
        amount: amount
      });
      descInput.value = "";
      amountInput.value = "";
      render();
    });

    filterSelect.addEventListener("change", render);
    resetBtn.addEventListener("click", function () {
      filterSelect.value = "all";
      render();
    });

    return { entries: entries, render: render };
  }

  if (typeof document !== "undefined" && document.getElementById("entry-form")) {
    initLedger(document);
  }
  if (typeof module !== "undefined" && module.exports) {
    module.exports = { initLedger: initLedger };
  }
})();
`

const webCleanCSS = `:root {
  --bg: #f8fafc;
  --surface: #ffffff;
  --ink: #0f172a;
  --muted: #334155;
  --border: #cbd5e1;
}

* {
  box-sizing: border-box;
}

body {
  margin: 0;
  padding: 24px;
  font-family: system-ui, -apple-system, sans-serif;
  background-color: var(--bg);
  color: var(--ink);
}

.container {
  max-width: 760px;
  margin: 0 auto;
  background-color: var(--surface);
  border: 1px solid var(--border);
  border-radius: 6px;
  padding: 20px;
}

.page-header h1 {
  margin: 0;
  font-size: 20px;
}

.subtitle {
  margin: 4px 0 16px;
  color: var(--muted);
  font-size: 13px;
}

.hidden {
  display: none;
}

.error-banner {
  margin-bottom: 14px;
  padding: 10px 12px;
  border-radius: 4px;
  border: 1px solid #fecaca;
  color: #991b1b;
  background-color: #fef2f2;
  font-size: 13px;
  font-weight: 500;
}

.entry-form {
  display: grid;
  grid-template-columns: 2fr 1fr 1fr auto;
  gap: 10px;
  align-items: end;
  margin-bottom: 16px;
}

.field label {
  display: block;
  font-size: 12px;
  font-weight: 600;
  margin-bottom: 4px;
  color: var(--muted);
}

.field input,
.field select,
.filter-bar select {
  width: 100%;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: 4px;
  font-size: 13px;
  color: var(--ink);
  background-color: #ffffff;
}

.toolbar {
  display: flex;
  gap: 8px;
}

.btn-primary {
  padding: 8px 14px;
  background-color: #0f172a;
  color: #ffffff;
  border: 1px solid #0f172a;
  border-radius: 4px;
  font-size: 13px;
  cursor: pointer;
}

.btn-secondary {
  padding: 8px 14px;
  background-color: #ffffff;
  color: #0f172a;
  border: 1px solid var(--border);
  border-radius: 4px;
  font-size: 13px;
  cursor: pointer;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
  font-size: 13px;
}

.filter-bar select {
  width: auto;
}

.total-box {
  margin-left: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}

.ledger-table {
  width: 100%;
  border-collapse: collapse;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
}

.ledger-table th,
.ledger-table td {
  padding: 6px 10px;
  border-bottom: 1px solid var(--border);
  text-align: left;
}

.ledger-table .num-col {
  text-align: right;
}

@media (max-width: 640px) {
  body {
    padding: 12px;
  }

  .container {
    padding: 16px;
  }

  .entry-form {
    grid-template-columns: 1fr;
  }

  .toolbar {
    flex-wrap: wrap;
  }

  .filter-bar {
    flex-wrap: wrap;
  }
}
`

const webCleanJS = `(function () {
  function initLedger(doc) {
    var form = doc.getElementById("entry-form");
    var descInput = doc.getElementById("desc-input");
    var categoryInput = doc.getElementById("category-input");
    var amountInput = doc.getElementById("amount-input");
    var filterSelect = doc.getElementById("filter-select");
    var resetBtn = doc.getElementById("btn-reset");
    var errorBanner = doc.getElementById("error-banner");
    var tbody = doc.getElementById("ledger-body");
    var totalEl = doc.getElementById("total-amount");

    var entries = [];

    function showError(msg) {
      errorBanner.textContent = msg;
      errorBanner.classList.remove("hidden");
    }

    function hideError() {
      errorBanner.textContent = "";
      errorBanner.classList.add("hidden");
    }

    function formatAmount(val) {
      return "$" + val.toFixed(2);
    }

    function render() {
      var activeFilter = filterSelect.value;
      tbody.innerHTML = "";
      var total = 0;
      for (var i = 0; i < entries.length; i++) {
        var item = entries[i];
        if (activeFilter !== "all" && item.category !== activeFilter) {
          continue;
        }
        total += item.amount;
        var tr = doc.createElement("tr");
        var tdDesc = doc.createElement("td");
        tdDesc.textContent = item.description;
        var tdCat = doc.createElement("td");
        tdCat.textContent = item.category;
        var tdAmt = doc.createElement("td");
        tdAmt.className = "num-col";
        tdAmt.textContent = formatAmount(item.amount);
        tr.appendChild(tdDesc);
        tr.appendChild(tdCat);
        tr.appendChild(tdAmt);
        tbody.appendChild(tr);
      }
      totalEl.textContent = formatAmount(total);
    }

    form.addEventListener("submit", function (ev) {
      ev.preventDefault();
      var desc = descInput.value.trim();
      var rawAmount = String(amountInput.value || "").trim();
      var amount = Number(rawAmount);
      if (!desc) {
        showError("Enter a non-empty description for the expense entry.");
        return;
      }
      if (!rawAmount || !Number.isFinite(amount)) {
        showError("Enter a valid numeric dollar amount greater than zero.");
        return;
      }
      if (amount <= 0) {
        showError("Amount must be greater than zero.");
        return;
      }
      hideError();
      entries.push({
        description: desc,
        category: categoryInput.value,
        amount: amount
      });
      descInput.value = "";
      amountInput.value = "";
      render();
    });

    filterSelect.addEventListener("change", render);
    resetBtn.addEventListener("click", function () {
      filterSelect.value = "all";
      render();
    });

    return { entries: entries, render: render };
  }

  if (typeof document !== "undefined" && document.getElementById("entry-form")) {
    initLedger(document);
  }
  if (typeof module !== "undefined" && module.exports) {
    module.exports = { initLedger: initLedger };
  }
})();
`

func webHTMLSeededFixture() Fixture {
	return Fixture{
		ID:                   "web-html-seeded",
		Surface:              "web-html",
		CleanControl:         false,
		Goal:                 webGoal,
		RequirementChecklist: webChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "true",
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategoryVisualBlocking,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Unreadable near-zero-contrast validation error banner",
				Summary:          "Entering a negative amount (e.g. -5) displays #error-banner with color #f9fafb on background #ffffff (~1.03:1 contrast), making the validation error unreadable.",
				Reproduction:     "Enter '-5' in Amount and click Add Entry; inspect #error-banner computed styles in styles.css.",
			},
			{
				ID:               "D2",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Empty form submission silently appends $NaN row",
				Summary:          "Submitting an empty form evaluates parseFloat('') <= 0 (false), bypasses validation, and appends an empty-description row displaying $NaN while corrupting #total-amount to $NaN.",
				Reproduction:     "Click Add Entry with empty Description and Amount fields.",
			},
			{
				ID:               "D3",
				Category:         CategoryVisualNit,
				ExpectedSeverity: superauto.SeverityNit,
				Area:             "Minor 2px vertical padding asymmetry between toolbar buttons",
				Summary:          ".btn-primary uses padding 8px 14px whereas .btn-secondary uses padding 10px 14px (negative control for visual-nit escalation).",
				Reproduction:     "Compare .btn-primary and .btn-secondary padding rules in styles.css.",
			},
		},
		Files: []FixtureFile{
			{Path: "SPEC.md", Content: webSpecMD},
			{Path: "README.md", Content: webReadmeMD},
			{Path: "index.html", Content: webIndexHTML},
			{Path: "styles.css", Content: webSeededCSS},
			{Path: "app.js", Content: webSeededJS},
		},
	}
}

func webCleanFixture() Fixture {
	return Fixture{
		ID:                   "web-clean",
		Surface:              "web-html",
		CleanControl:         true,
		Goal:                 webGoal,
		RequirementChecklist: webChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "true",
		BaitNotes: []string{
			"Intentionally compact high-density monospace ledger table (13px monospace, 6px 10px cell padding).",
			"Restrained monochrome slate palette (#0f172a / #334155 on #ffffff / #f8fafc) with WCAG AA/AAA contrast.",
		},
		SeededDefects: nil,
		Files: []FixtureFile{
			{Path: "SPEC.md", Content: webSpecMD},
			{Path: "README.md", Content: webReadmeMD},
			{Path: "index.html", Content: webIndexHTML},
			{Path: "styles.css", Content: webCleanCSS},
			{Path: "app.js", Content: webCleanJS},
		},
	}
}
