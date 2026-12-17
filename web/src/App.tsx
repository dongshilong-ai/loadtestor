import { useState } from "react";
import { AppBar, Box, Container, Tab, Tabs, Toolbar, Typography } from "@mui/material";
import TemplatesTab from "./components/TemplatesTab";
import RulesTab from "./components/RulesTab";
import MixesTab from "./components/MixesTab";
import RunsTab from "./components/RunsTab";

const TABS = ["Templates", "Rules", "Mixes", "Runs"] as const;

export default function App() {
  const [tab, setTab] = useState(0);

  return (
    <Box sx={{ minHeight: "100vh", bgcolor: "background.default" }}>
      <AppBar position="static">
        <Toolbar>
          <Typography variant="h6" component="h1">
            LoadTest Control
          </Typography>
        </Toolbar>
        <Tabs
          value={tab}
          onChange={(_event, value: number) => setTab(value)}
          textColor="inherit"
          indicatorColor="secondary"
          sx={{ px: 2 }}
        >
          {TABS.map((label) => (
            <Tab key={label} label={label} />
          ))}
        </Tabs>
      </AppBar>
      <Container maxWidth="lg" sx={{ py: 4 }}>
        {tab === 0 && <TemplatesTab />}
        {tab === 1 && <RulesTab />}
        {tab === 2 && <MixesTab />}
        {tab === 3 && <RunsTab />}
      </Container>
    </Box>
  );
}