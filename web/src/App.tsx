import { useState, type ReactNode } from "react";
import AccountTreeOutlinedIcon from "@mui/icons-material/AccountTreeOutlined";
import DescriptionOutlinedIcon from "@mui/icons-material/DescriptionOutlined";
import MenuIcon from "@mui/icons-material/Menu";
import PlayCircleOutlineIcon from "@mui/icons-material/PlayCircleOutline";
import SettingsOutlinedIcon from "@mui/icons-material/SettingsOutlined";
import {
  AppBar,
  Box,
  Divider,
  Drawer,
  IconButton,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Toolbar,
  Typography,
  useMediaQuery,
  useTheme,
} from "@mui/material";
import TemplatesSection from "./components/TemplatesSection";
import PlansSection from "./components/PlansSection";
import RunsSection from "./components/RunsSection";
import RunLauncher from "./components/RunLauncher";
import SettingsSection from "./components/SettingsSection";

type Section = "templates" | "plans" | "runs" | "settings";

const DRAWER_WIDTH = 248;

const NAV_ITEMS: { key: Section; label: string; icon: ReactNode }[] = [
  { key: "templates", label: "Messages", icon: <DescriptionOutlinedIcon /> },
  { key: "plans", label: "Message Mixes", icon: <AccountTreeOutlinedIcon /> },
  { key: "runs", label: "Executions", icon: <PlayCircleOutlineIcon /> },
  { key: "settings", label: "Settings", icon: <SettingsOutlinedIcon /> },
];

export default function App() {
  const theme = useTheme();
  const isDesktop = useMediaQuery(theme.breakpoints.up("md"));

  const [section, setSection] = useState<Section>("templates");
  const [mobileOpen, setMobileOpen] = useState(false);
  const [selectedTemplateId, setSelectedTemplateId] = useState("");
  const [selectedPlanId, setSelectedPlanId] = useState("");
  const [selectedRunId, setSelectedRunId] = useState("");
  const [launcher, setLauncher] = useState<{ open: boolean; planId: string }>({
    open: false,
    planId: "",
  });
  const [runsRefreshKey, setRunsRefreshKey] = useState(0);

  const navigate = (next: Section) => {
    setLauncher({ open: false, planId: "" });
    setSection(next);
    setMobileOpen(false);
  };

  const openRun = (id: string) => {
    setSelectedRunId(id);
    navigate("runs");
  };

  const openPlan = (id: string) => {
    setSelectedPlanId(id);
    navigate("plans");
  };

  const openLauncher = (planId = "") => {
    setLauncher({ open: true, planId });
  };

  const onRunCreated = (runId: string) => {
    setLauncher({ open: false, planId: "" });
    setRunsRefreshKey((key) => key + 1);
    setSelectedRunId(runId);
    navigate("runs");
  };

  const drawerContent = (
    <Box sx={{ height: "100%" }}>
      <Toolbar />
      <Divider />
      <List sx={{ px: 1.5, py: 1 }}>
        {NAV_ITEMS.map((item) => {
          const active = section === item.key;
          return (
            <ListItemButton
              key={item.key}
              selected={active}
              onClick={() => navigate(item.key)}
              sx={{
                borderRadius: 2,
                mb: 0.5,
                "&.Mui-selected": {
                  bgcolor: "rgba(37, 99, 235, 0.1)",
                  "&:hover": { bgcolor: "rgba(37, 99, 235, 0.14)" },
                },
              }}
            >
              <ListItemIcon
                sx={{
                  minWidth: 40,
                  color: active ? "primary.main" : "text.secondary",
                }}
              >
                {item.icon}
              </ListItemIcon>
              <ListItemText
                primary={item.label}
                primaryTypographyProps={{ fontWeight: 600 }}
              />
            </ListItemButton>
          );
        })}
      </List>
    </Box>
  );

  return (
    <Box sx={{ display: "flex", minHeight: "100vh", bgcolor: "background.default" }}>
      <AppBar position="fixed" sx={{ zIndex: (muiTheme) => muiTheme.zIndex.drawer + 1 }}>
        <Toolbar>
          {!isDesktop && (
            <IconButton
              color="inherit"
              edge="start"
              onClick={() => setMobileOpen(true)}
              sx={{ mr: 1 }}
              aria-label="Open navigation"
            >
              <MenuIcon />
            </IconButton>
          )}
          <PlayCircleOutlineIcon sx={{ mr: 1.5, opacity: 0.9 }} />
          <Typography variant="h6" sx={{ fontWeight: 700, letterSpacing: 0.2 }}>
            LoadTest Control
          </Typography>
        </Toolbar>
      </AppBar>

      <Box component="nav" sx={{ width: { xs: 0, md: DRAWER_WIDTH }, flexShrink: { md: 0 } }}>
        <Drawer
          variant={isDesktop ? "permanent" : "temporary"}
          open={isDesktop ? true : mobileOpen}
          onClose={() => setMobileOpen(false)}
          ModalProps={{ keepMounted: true }}
          sx={{
            "& .MuiDrawer-paper": {
              width: DRAWER_WIDTH,
              boxSizing: "border-box",
              borderRight: "1px solid",
              borderColor: "divider",
            },
          }}
        >
          {drawerContent}
        </Drawer>
      </Box>

      <Box component="main" sx={{ flexGrow: 1, minWidth: 0, p: { xs: 2, md: 4 } }}>
        <Toolbar />
        {launcher.open ? (
          <RunLauncher
            initialPlanId={launcher.planId}
            onCancel={() => setLauncher({ open: false, planId: "" })}
            onCreated={onRunCreated}
          />
        ) : (
          <>
            {section === "templates" && (
              <TemplatesSection
                selectedTemplateId={selectedTemplateId}
                onSelectTemplate={setSelectedTemplateId}
              />
            )}
            {section === "plans" && (
              <PlansSection
                selectedPlanId={selectedPlanId}
                onSelectPlan={setSelectedPlanId}
                onOpenRun={openRun}
                onLaunch={openLauncher}
              />
            )}
            {section === "runs" && (
              <RunsSection
                selectedRunId={selectedRunId}
                onSelectRun={setSelectedRunId}
                onOpenPlan={openPlan}
                onNewRun={() => openLauncher("")}
                refreshKey={runsRefreshKey}
              />
            )}
            {section === "settings" && <SettingsSection />}
          </>
        )}
      </Box>
    </Box>
  );
}