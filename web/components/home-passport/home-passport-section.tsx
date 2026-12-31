"use client";

import { KeyboardEvent, useRef, useState } from "react";
import type { HomePassport, HomeTeamMember } from "@/lib/types";
import { AssetsPanel } from "./assets-panel";
import { DocumentsPanel } from "./documents-panel";
import { SpacesPanel } from "./spaces-panel";
import { TeamPanel } from "./team-panel";

type PassportTabID = "spaces" | "assets" | "documents" | "team";
const PASSPORT_TAB_IDS: PassportTabID[] = ["spaces", "assets", "documents", "team"];

type HomePassportSectionProps = {
  homeownerID: string;
  passport: HomePassport;
  loading: boolean;
  onRefresh: () => Promise<void>;
  onInviteTeamMember?: (member: HomeTeamMember) => void;
};

export function HomePassportSection({
  homeownerID,
  passport,
  loading,
  onRefresh,
  onInviteTeamMember,
}: HomePassportSectionProps) {
  const [activeTab, setActiveTab] = useState<PassportTabID>("spaces");
  const tabRefs = useRef<Partial<Record<PassportTabID, HTMLButtonElement | null>>>({});

  const tabs: Array<{ id: PassportTabID; label: string; count: number }> = [
    { id: "spaces", label: "Spaces", count: passport.spaces.length },
    { id: "assets", label: "Systems & appliances", count: passport.assets.length },
    { id: "documents", label: "Manuals & documents", count: passport.documents.length },
    { id: "team", label: "Home Team", count: passport.team_members.length },
  ];

  function chooseTab(nextTab: PassportTabID) {
    setActiveTab(nextTab);
    tabRefs.current[nextTab]?.scrollIntoView({ inline: "center", block: "nearest" });
  }

  function handleKeyDown(event: KeyboardEvent<HTMLButtonElement>, currentIndex: number) {
    let nextIndex = -1;
    if (event.key === "ArrowRight") nextIndex = (currentIndex + 1) % PASSPORT_TAB_IDS.length;
    else if (event.key === "ArrowLeft") nextIndex = (currentIndex - 1 + PASSPORT_TAB_IDS.length) % PASSPORT_TAB_IDS.length;
    else if (event.key === "Home") nextIndex = 0;
    else if (event.key === "End") nextIndex = PASSPORT_TAB_IDS.length - 1;
    if (nextIndex >= 0) {
      event.preventDefault();
      const target = PASSPORT_TAB_IDS[nextIndex];
      chooseTab(target);
      tabRefs.current[target]?.focus();
    }
  }

  return (
    <section className="section-card passport-section" aria-labelledby="home-passport-heading">
      <div className="section-heading-row">
        <div>
          <p className="kicker">Home Passport</p>
          <h2 id="home-passport-heading">Rooms, systems, manuals, and Home Team</h2>
        </div>
        {loading ? <span className="section-count">Updating...</span> : null}
      </div>

      <div className="passport-tabs-rail" role="tablist" aria-label={`Home Passport sections for ${passport.property.label}`}>
        {tabs.map((tab, index) => {
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              ref={(el) => { tabRefs.current[tab.id] = el; }}
              role="tab"
              id={`passport-tab-${tab.id}`}
              aria-selected={selected}
              aria-controls={`passport-panel-${tab.id}`}
              tabIndex={selected ? 0 : -1}
              className="passport-tab"
              type="button"
              onClick={() => chooseTab(tab.id)}
              onKeyDown={(event) => handleKeyDown(event, index)}
            >
              <span>{tab.label}</span>
              <span className="tab-count">{tab.count}</span>
            </button>
          );
        })}
      </div>

      <div
        role="tabpanel"
        id={`passport-panel-${activeTab}`}
        aria-labelledby={`passport-tab-${activeTab}`}
      >
        {activeTab === "spaces" ? (
          <SpacesPanel
            homeownerID={homeownerID}
            propertyID={passport.property.id}
            propertyLabel={passport.property.label}
            spaces={passport.spaces}
            onRefresh={onRefresh}
          />
        ) : null}

        {activeTab === "assets" ? (
          <AssetsPanel
            homeownerID={homeownerID}
            propertyID={passport.property.id}
            propertyLabel={passport.property.label}
            assets={passport.assets}
            spaces={passport.spaces}
            onRefresh={onRefresh}
          />
        ) : null}

        {activeTab === "documents" ? (
          <DocumentsPanel
            homeownerID={homeownerID}
            propertyID={passport.property.id}
            propertyLabel={passport.property.label}
            documents={passport.documents}
            assets={passport.assets}
            onRefresh={onRefresh}
          />
        ) : null}

        {activeTab === "team" ? (
          <TeamPanel
            homeownerID={homeownerID}
            propertyID={passport.property.id}
            propertyLabel={passport.property.label}
            members={passport.team_members}
            onRefresh={onRefresh}
            onInviteMember={onInviteTeamMember}
          />
        ) : null}
      </div>
    </section>
  );
}
