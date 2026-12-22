// The pages work without this file. It adds copy buttons, system detection, a key filter and the current section.
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

// If the clipboard is blocked, try the older command. It leaves the text selected, so the keyboard still works.
async function copyText(code) {
  try {
    await navigator.clipboard.writeText(code.textContent);
    return true;
  } catch {
    getSelection().selectAllChildren(code);
  }
  try {
    return document.execCommand("copy");
  } catch {
    return false;
  }
}

const blocks = $$(".code");
if (blocks.length) {
  const status = document.createElement("p");
  status.className = "quiet-text";
  status.setAttribute("role", "status");
  document.body.append(status);

  for (const block of blocks) {
    const code = block.querySelector("code");
    const button = document.createElement("button");
    let timer;
    button.type = "button";
    button.className = "copy";
    button.textContent = "Copy";
    button.addEventListener("click", async () => {
      const ok = await copyText(code);
      clearTimeout(timer);
      button.dataset.state = ok ? "copied" : "selected";
      button.textContent = ok ? "Copied" : "Selected";
      status.textContent = ok
        ? "Copied"
        : "Copy is blocked. The text is selected, so copy it with your keyboard.";
      timer = setTimeout(() => {
        delete button.dataset.state;
        button.textContent = "Copy";
        status.textContent = "";
      }, 2500);
    });
    block.classList.add("has-copy");
    block.append(button);
  }
}

// Installer. The address wins, then the last choice, then the reader's system. Phones keep the default.
const systems = $$('input[name="os"]');
const nameOf = (input) => input.id.replace("os-", "");

function openSystem() {
  const input = systems.find((item) => location.hash === `#install-${nameOf(item)}`);
  if (!input) return false;
  input.checked = true;
  document.getElementById(`install-${nameOf(input)}`).scrollIntoView();
  return true;
}

// Storage can be blocked. The choice then lasts for this page only.
function savedSystem(value) {
  try {
    if (value) localStorage.setItem("mouse-os", value);
    return localStorage.getItem("mouse-os");
  } catch {
    return null;
  }
}

if (systems.length) {
  if (!openSystem()) {
    const agent = navigator.userAgent;
    const linux = /Linux|X11/.test(agent) && !/Android/.test(agent);
    const found = /Windows/.test(agent) ? "windows" : linux ? "linux" : "macos";
    const input = document.getElementById(`os-${savedSystem()}`) ?? document.getElementById(`os-${found}`);
    input.checked = true;
  }
  addEventListener("hashchange", openSystem);
  for (const input of systems) {
    input.addEventListener("change", () => {
      savedSystem(nameOf(input));
      history.replaceState(null, "", `#install-${nameOf(input)}`);
    });
  }
}

// A click on a chamber picks its command.
for (const cell of $$(".plot .cell")) {
  cell.style.cursor = "pointer";
  cell.addEventListener("click", () => {
    document.getElementById(cell.classList[1].replace("cell", "step")).checked = true;
  });
}

// Menus close after a choice.
for (const menu of $$("[popover]")) {
  menu.addEventListener("click", (event) => {
    if (event.target.closest("a") && menu.matches(":popover-open")) menu.hidePopover();
  });
}

// Key filter.
const filter = document.querySelector(".filter");
if (filter) {
  const input = filter.querySelector("input");
  const status = filter.querySelector("p");
  const tables = $$(".keys");
  filter.hidden = false;
  input.addEventListener("input", () => {
    const words = input.value.toLowerCase().split(/\s+/).filter(Boolean);
    let count = 0;
    for (const table of tables) {
      const title = table.caption.textContent.toLowerCase();
      let shown = 0;
      for (const row of $$("tbody tr", table)) {
        const text = `${row.textContent.toLowerCase()} ${title}`;
        row.hidden = !words.every((word) => text.includes(word));
        if (!row.hidden) shown++;
      }
      table.hidden = !shown;
      count += shown;
    }
    status.textContent = !words.length
      ? ""
      : count
        ? `${count} found`
        : "Nothing matches. Try a shorter word.";
  });
}

// Mark the section being read in the guide's table of contents.
const links = new Map($$(".toc a").map((link) => [link.hash.slice(1), link]));
if (links.size && "IntersectionObserver" in window) {
  const observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        for (const link of links.values()) link.removeAttribute("aria-current");
        links.get(entry.target.id).setAttribute("aria-current", "true");
      }
    },
    { rootMargin: "-25% 0px -74% 0px" },
  );
  for (const id of links.keys()) observer.observe(document.getElementById(id));
}
