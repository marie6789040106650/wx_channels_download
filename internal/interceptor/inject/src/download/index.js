/// <reference path="../utils.js" />
/// <reference path="core.js" />
/**
 * @file 下载管理页面入口
 */
function handleDownloadPageKeyboardActivation(event, activate) {
  if (event.key !== " " && event.key !== "Enter") {
    return;
  }
  event.preventDefault();
  activate();
}

function DownloadPageActionButton(props) {
  function activate() {
    props.onClick();
  }

  return View(
    {
      type: "button",
      class: ["wx-dl-page-action", props.class].filter(Boolean).join(" "),
      attributes: {
        role: "button",
        tabindex: "0",
      },
      onClick: activate,
      onKeyDown(event) {
        handleDownloadPageKeyboardActivation(event, activate);
      },
    },
    [
      Timeless.Icon({ name: props.icon, size: props.iconSize || 16 }),
      View({ class: "wx-dl-page-action-label" }, [props.label]),
    ],
  );
}

function DownloadPageStatusCounts(props) {
  const vm$ = props.store;
  const status_counts_ = vm$.state.status_counts;
  const active_status_ = vm$.state.active_status;
  return View({ class: "wx-dl-page-counts" }, [
    For({
      each: DOWNLOAD_STATUS_COUNT_ITEMS,
      render(item) {
        return View(
          {
            type: "button",
            attributes: {
              "aria-pressed": computed(active_status_, (status) =>
                status === item.key ? "true" : "false",
              ),
              role: "button",
              tabindex: "0",
            },
            class: computed(active_status_, (status) =>
              [
                "wx-dl-page-count",
                "wx-dl-page-count-filter",
                status === item.key ? "wx-dl-page-count-active" : "",
                item.key === "error" ? "wx-dl-page-count-error" : "",
              ]
                .filter(Boolean)
                .join(" "),
            ),
            onClick() {
              vm$.methods.setStatusFilter(item.key);
            },
            onKeyDown(event) {
              handleDownloadPageKeyboardActivation(event, () => {
                vm$.methods.setStatusFilter(item.key);
              });
            },
          },
          [
            View({ class: "wx-dl-page-count-label" }, [item.label]),
            View({ class: "wx-dl-page-count-value" }, [
              computed(status_counts_, (counts) => {
                return String(get_download_status_count(counts, item));
              }),
            ]),
          ],
        );
      },
    }),
  ]);
}

function DownloadPageStatusActions(props) {
  const vm$ = props.store;
  return View({ class: "wx-dl-page-status-actions" }, [
    DownloadPageActionButton({
      icon: "play",
      iconSize: 14,
      label: "全部开始",
      class: "wx-dl-page-action-compact",
      onClick() {
        vm$.methods.startAllTasks();
      },
    }),
    DownloadPageActionButton({
      icon: "pause",
      iconSize: 14,
      label: "全部暂停",
      class: "wx-dl-page-action-compact",
      onClick() {
        vm$.methods.pauseAllTasks();
      },
    }),
  ]);
}

function DownloadPageTopBar() {
  function openContentWorkbench() {
    window.location.assign("/");
  }

  function openDownloadTasks() {
    window.location.assign("/download");
  }

  return View({ type: "header", class: "wx-dl-page-topbar" }, [
    View(
      {
        type: "a",
        class: "wx-dl-page-brand",
        attributes: {
          href: "/",
          "aria-label": "内容工作台首页",
          role: "link",
          tabindex: "0",
        },
        onClick: openContentWorkbench,
        onKeyDown(event) {
          handleDownloadPageKeyboardActivation(event, openContentWorkbench);
        },
      },
      [
        View({ class: "wx-dl-page-brand-mark" }, ["微"]),
        View({ class: "wx-dl-page-brand-copy" }, [
          View({ type: "strong" }, ["内容工作台"]),
          View({ type: "small" }, ["本机筛选与下载"]),
        ]),
      ],
    ),
    View(
      {
        type: "nav",
        class: "wx-dl-page-nav",
        attributes: {
          "aria-label": "页面导航",
        },
      },
      [
        View(
          {
            type: "a",
            class: "wx-dl-page-nav-link",
            attributes: {
              href: "/",
              role: "link",
              tabindex: "0",
            },
            onClick: openContentWorkbench,
            onKeyDown(event) {
              handleDownloadPageKeyboardActivation(event, openContentWorkbench);
            },
          },
          ["内容"],
        ),
        View(
          {
            type: "a",
            class: "wx-dl-page-nav-link wx-dl-page-nav-active",
            attributes: {
              href: "/download",
              "aria-current": "page",
              role: "link",
              tabindex: "0",
            },
            onClick: openDownloadTasks,
            onKeyDown(event) {
              handleDownloadPageKeyboardActivation(event, openDownloadTasks);
            },
          },
          ["任务"],
        ),
      ],
    ),
  ]);
}

function DownloadPageHero() {
  return View({ type: "section", class: "wx-dl-page-hero" }, [
    View({ class: "wx-dl-page-hero-copy" }, [
      View({ type: "p", class: "wx-dl-page-eyebrow" }, [
        "LOCAL DOWNLOAD QUEUE",
      ]),
      View({ type: "h1" }, ["下载任务"]),
      View({ type: "p", class: "wx-dl-page-description" }, [
        "查看下载进度，筛选任务并控制队列。内容仍在“内容工作台”中选择，创建后会出现在这里。",
      ]),
    ]),
    View({ class: "wx-dl-page-context-card" }, [
      View({ class: "wx-dl-page-context-icon" }, [
        Timeless.Icon({ name: "download", size: 18 }),
      ]),
      View({ class: "wx-dl-page-context-copy" }, [
        View({ type: "strong" }, ["本机下载队列"]),
        View({ type: "small" }, ["任务和文件仅保存在当前设备"]),
      ]),
    ]),
  ]);
}

function DownloadPageTaskActions(props) {
  const vm$ = props.store;
  const selected_task_count_ = vm$.state.selected_task_count;
  return View({ class: "wx-dl-page-task-toolbar" }, [
    View({ class: "wx-dl-page-task-heading" }, [
      View({ type: "h2" }, ["任务列表"]),
      View({ type: "p" }, [
        computed(selected_task_count_, (count) => {
          return count > 0
            ? `已选择 ${count} 个任务，可批量删除`
            : "可逐项勾选，按住 Shift 连续选择";
        }),
      ]),
    ]),
    View({ class: "wx-dl-page-actions" }, [
      DownloadPageActionButton({
        icon: "trash2",
        label: computed(selected_task_count_, (count) => {
          return count > 0 ? `删除选中 ${count}` : "删除选中";
        }),
        class: "wx-dl-page-action-danger",
        onClick() {
          vm$.methods.requestDeleteSelectedTasks(false);
        },
      }),
      DownloadPageActionButton({
        icon: "trash2",
        label: "清空记录",
        class: "wx-dl-page-action-danger",
        onClick() {
          vm$.methods.requestClearTasks(false);
        },
      }),
    ]),
  ]);
}

function DownloaderPageView(props) {
  const vm$ = props.store;

  return View(
    {
      class: "wx-dl-page-root",
      onMounted() {
        vm$.ready();
      },
    },
    [
      DownloadPageTopBar(),
      View({ type: "main", class: "wx-dl-page-main" }, [
        DownloadPageHero(),
        View({ class: "wx-dl-page-statusbar" }, [
          View({ class: "wx-dl-page-statusbar-copy" }, [
            View({ type: "h2" }, ["队列概览"]),
            View({ type: "p" }, ["选择状态可快速筛选当前任务列表"]),
          ]),
          View({ class: "wx-dl-page-statusbar-inner" }, [
            DownloadPageStatusCounts({ store: vm$ }),
            DownloadPageStatusActions({ store: vm$ }),
          ]),
        ]),
        View({ type: "section", class: "wx-dl-page-list-panel" }, [
          DownloadPageTaskActions({ store: vm$ }),
          View({ class: "wx-dl-page-list-wrap" }, [
            DownloadTaskListView({
              store: vm$,
              class: "wx-dl-page-list wx-dl-dark-scroll",
              padding: "0",
              itemClass: "wx-dl-page-item",
              skeletonClass: "wx-dl-page-item",
              emptyClass: "wx-dl-page-empty",
              size: 12,
              paddingBottom: 24,
              showCheckbox: true,
            }),
          ]),
        ]),
        TaskDeleteConfirmDialog({
          store: vm$,
        }),
        ClearTasksConfirmDialog({
          store: vm$,
        }),
      ]),
    ],
  );
}

(() => {
  function mount() {
    let root = document.getElementById("app");
    if (!root) {
      root = document.createElement("div");
      root.id = "app";
      document.body.appendChild(root);
    }
    document.body.classList.add("wx-dl-page-body");
    const vm$ = DownloaderPanelViewModel({
      enableDropdownMenu: false,
      fixedListHeight: false,
      initial_status: "all",
      sort_by_status: false,
      syncListContentHeight: false,
    });
    Timeless.DOM.render(DownloaderPageView({ store: vm$ }), root);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", mount, { once: true });
    return;
  }
  mount();
})();
