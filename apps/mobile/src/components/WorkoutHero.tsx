import React from "react";
import { View, Text, StyleSheet, TouchableOpacity } from "react-native";
import { LinearGradient } from "expo-linear-gradient";
import { Ionicons } from "@expo/vector-icons";

import { colors, spacing, borderRadius, typography } from "../theme";

export interface WorkoutHeroStat {
  icon: React.ComponentProps<typeof Ionicons>["name"];
  value: string | number;
  label: string;
}

interface WorkoutHeroProps {
  gradientColors: [string, string];
  title: string;
  onBack: () => void;
  // Ações no canto superior direito (editar/excluir)
  actions?: React.ReactNode;
  goalLabel?: string;
  // Badges depois do objetivo (ex.: cronômetro da sessão)
  badges?: React.ReactNode;
  description?: string;
  stats: WorkoutHeroStat[];
}

// Cabeçalho em gradiente da tela do treino, nos modos plano e sessão
export const WorkoutHero: React.FC<WorkoutHeroProps> = ({
  gradientColors,
  title,
  onBack,
  actions,
  goalLabel,
  badges,
  description,
  stats,
}) => (
  <LinearGradient
    colors={gradientColors}
    start={{ x: 0, y: 0 }}
    end={{ x: 1, y: 1 }}
    style={styles.hero}
  >
    <TouchableOpacity onPress={onBack} style={styles.backButton}>
      <Ionicons name="arrow-back" size={24} color={colors.white} />
    </TouchableOpacity>

    {actions}

    <View style={styles.heroContent}>
      <View style={styles.badgesRow}>
        {goalLabel && (
          <View style={styles.goalBadge}>
            <Text style={styles.goalBadgeText}>{goalLabel}</Text>
          </View>
        )}
        {badges}
      </View>
      <Text style={styles.heroTitle}>{title}</Text>
      {description ? (
        <Text style={styles.heroDescription}>{description}</Text>
      ) : null}
    </View>

    <View style={styles.heroStats}>
      {stats.map((stat, index) => (
        <React.Fragment key={stat.label}>
          {index > 0 && <View style={styles.heroStatDivider} />}
          <View style={styles.heroStat}>
            <Ionicons
              name={stat.icon}
              size={20}
              color="rgba(255,255,255,0.8)"
            />
            <Text style={styles.heroStatValue}>{stat.value}</Text>
            <Text style={styles.heroStatLabel}>{stat.label}</Text>
          </View>
        </React.Fragment>
      ))}
    </View>
  </LinearGradient>
);

const styles = StyleSheet.create({
  hero: {
    paddingTop: spacing.md,
    paddingBottom: spacing.xl,
    paddingHorizontal: spacing.lg,
    borderBottomLeftRadius: borderRadius.xl,
    borderBottomRightRadius: borderRadius.xl,
  },
  backButton: {
    width: 40,
    height: 40,
    alignItems: "center",
    justifyContent: "center",
    backgroundColor: "rgba(255,255,255,0.2)",
    borderRadius: borderRadius.full,
  },
  heroContent: {
    marginTop: spacing.lg,
    marginBottom: spacing.xl,
  },
  badgesRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
    marginBottom: spacing.sm,
  },
  goalBadge: {
    alignSelf: "flex-start",
    backgroundColor: "rgba(255,255,255,0.2)",
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs,
    borderRadius: borderRadius.full,
  },
  goalBadgeText: {
    fontSize: typography.xs,
    fontWeight: typography.bold,
    color: colors.white,
  },
  heroTitle: {
    fontSize: typography.xxxl,
    fontWeight: typography.bold,
    color: colors.white,
    marginBottom: spacing.xs,
  },
  heroDescription: {
    fontSize: typography.md,
    color: "rgba(255,255,255,0.8)",
  },
  heroStats: {
    flexDirection: "row",
    justifyContent: "space-around",
    backgroundColor: "rgba(255,255,255,0.15)",
    borderRadius: borderRadius.lg,
    paddingVertical: spacing.md,
  },
  heroStat: {
    alignItems: "center",
    gap: spacing.xs,
  },
  heroStatValue: {
    fontSize: typography.xl,
    fontWeight: typography.bold,
    color: colors.white,
  },
  heroStatLabel: {
    fontSize: typography.xs,
    color: "rgba(255,255,255,0.7)",
  },
  heroStatDivider: {
    width: 1,
    backgroundColor: "rgba(255,255,255,0.2)",
  },
});
